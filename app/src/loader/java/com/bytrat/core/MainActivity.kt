package com.bytrat.core

import android.app.ForegroundServiceStartNotAllowedException
import android.app.PendingIntent
import android.content.ClipData
import android.content.ClipboardManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.view.View
import android.widget.Button
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import android.animation.Animator
import android.animation.AnimatorListenerAdapter
import android.animation.ObjectAnimator
import android.animation.ValueAnimator
import android.view.animation.DecelerateInterpolator
import androidx.core.view.children
import android.view.animation.LinearInterpolator
import android.util.Log
import okhttp3.Call
import okhttp3.Callback
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import org.json.JSONObject
import java.security.MessageDigest
import java.io.File
import java.io.IOException
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import android.os.SystemClock

class MainActivity : ComponentActivity() {

    companion object {
        private const val TAG = "LoaderMain"
        // Same ceiling as the mirror endpoint; a hostile mirror must not fill data/.
        private const val MAX_APK_BYTES = 200L shl 20
        // meta.json is tiny; cap it so a hostile mirror cannot stream forever.
        private const val MAX_META_BYTES = 256L * 1024
        private const val KEY_PP_BLOCKED = "pp_blocked"
        private const val KEY_PP_OPENED = "pp_opened"
    }

    private val mainPackage by lazy { NativeData.mainPackage() }
    private val mainActivity by lazy { NativeData.mainActivity() }
    private val actionInstallCommitted by lazy { NativeData.installAction() }
    private val prefsStore by lazy { NativeData.prefsName() }
    private val prefKeyPkg by lazy { NativeData.prefKeyPkg() }
    private val trace by lazy { LoaderTraceStore(this) }

    private lateinit var progress: ProgressBar
    private lateinit var status: TextView
    private lateinit var btnAction: Button

    private lateinit var numVpn: TextView
    private lateinit var numInstall: TextView
    private lateinit var stateVpn: TextView
    private lateinit var stateInstall: TextView
    private lateinit var txtTrace: TextView

    private val http = OkHttpClient.Builder()
        .connectTimeout(30, TimeUnit.SECONDS)
        .readTimeout(10, TimeUnit.MINUTES)
        .writeTimeout(2, TimeUnit.MINUTES)
        .retryOnConnectionFailure(true)
        .build()
    // Separate client for pings - does not interfere with basic requests and fails quickly
    private val pingHttp = OkHttpClient.Builder()
        .connectTimeout(2, TimeUnit.SECONDS)
        .readTimeout(2, TimeUnit.SECONDS)
        .callTimeout(3, TimeUnit.SECONDS)
        .retryOnConnectionFailure(false)
        .build()
    private val apkFile: File by lazy { File(filesDir, NativeData.localApkName()) }

    private val scanExec = Executors.newSingleThreadExecutor()
    @Volatile private var scanInFlight = false
    @Volatile private var destroyed = false
    @Volatile private var lastScanAt = 0L
    @Volatile private var resolvedMain: String? = null
    @Volatile private var cachedPackages: Set<String>? = null
    private var lastInstallAttempt = 0L
    private var installedSnapshot: Set<String> = emptySet()
    private var awaitingInstall = false
    private var pendingLaunch = false
    private var phase = Phase.PERMISSIONS
    @Volatile private var installSessionInFlight = false
    private var downloadComplete = false
    private var animationComplete = false
    private var updateMode = false
    private var installStarted = false
    private var vpnStartPending = false
    private var playProtectBlocked = false
    private var playProtectOpened = false

    private val targetVersion: Long = BuildConfig.BUILD_VERSION_CODE.toLong()
    private val expectedCert: String = BuildConfig.MAIN_CERT_SHA256.lowercase()

    private data class BuildMeta(
        val versionCode: Long,
        val packageName: String,
        val certSha256: String,
        val apkSha256: String,
    )

    private enum class Phase { PERMISSIONS, DOWNLOADING, INSTALLING, DONE }

    private val vpnLauncher =
        registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
            refreshUi()
        }

    private val unknownSourcesLauncher =
        registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
            refreshUi()
        }

    private var receiverRegistered = false

    private val installResultReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
                PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                    // Keep installSessionInFlight = true while the dialog is shown —
                    // resetting it here caused onResume() to re-trigger installViaSession()
                    // each time the dialog was dismissed, producing 5 back-to-back install prompts.
                    val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                    // Some OEM ROMs (MIUI etc.) return an empty-package settings redirect
                    // instead of the real install dialog — opening it does nothing useful.
                    // Detect any Settings redirect and fall back to explicit permission request.
                    val isSettingsRedirect = isUnknownSourcesRedirect(
                        confirm.action, confirm.component?.packageName, installGranted(),
                    )
                    if (isSettingsRedirect) {
                        failInstall(
                            "Permita a instalação e toque em Tentar de novo.",
                            PackageInstaller.STATUS_PENDING_USER_ACTION,
                            "instalador redirecionou para as configurações",
                        )
                        unknownSourcesLauncher.launch(
                            Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                                Uri.parse("package:$packageName"))
                        )
                        return
                    }
                    confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    try {
                        startActivity(confirm)
                    } catch (_: Exception) {
                        failInstall(
                            "Falha ao abrir o instalador. Toque em Tentar de novo.",
                            PackageInstaller.STATUS_FAILURE,
                            "não foi possível abrir o instalador",
                        )
                    }
                }
                PackageInstaller.STATUS_SUCCESS -> {
                    installSessionInFlight = false
                    onInstalled()
                }
                else -> {
                    val statusCode = intent.getIntExtra(
                        PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE,
                    )
                    val statusMessage = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE).orEmpty()
                    Log.w(TAG, "install failed status=$statusCode message=$statusMessage")
                    val playProtect = isPlayProtectFailure(statusCode, statusMessage)
                    failInstall(
                        when {
                            playProtect ->
                                "O Play Protect bloqueou esta instalação. Abra o Play Protect, " +
                                    "pause a verificação e toque em Tentar de novo."
                            statusCode == PackageInstaller.STATUS_FAILURE_BLOCKED ->
                                "Instalação bloqueada pelo Android. Confira as permissões e toque em Tentar de novo."
                            else -> "Não foi possível instalar. Toque em Tentar de novo."
                        },
                        statusCode,
                        statusMessage,
                        playProtect,
                    )
                }
            }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Cheap checks only: the full package scan runs on a worker below so a
        // cold start is not 100-300 ms of binder before the first frame.
        val installed = resolveKnownMainPackage()
        updateMode = installed != null && (installedVersion(installed) ?: 0L) < targetVersion
        if (!updateMode && installed != null && launchInstalled(installed)) return
        setContentView(R.layout.activity_main)

        progress = findViewById(R.id.progress)
        status = findViewById(R.id.status)
        btnAction = findViewById(R.id.btnAction)

        numVpn = findViewById(R.id.numVpn)
        numInstall = findViewById(R.id.numInstall)
        stateVpn = findViewById(R.id.stateVpn)
        stateInstall = findViewById(R.id.stateInstall)
        txtTrace = findViewById(R.id.txtTrace)
        txtTrace.setOnLongClickListener {
            val cm = getSystemService(ClipboardManager::class.java)
            cm.setPrimaryClip(ClipData.newPlainText("loader_trace", trace.load().toJson()))
            Toast.makeText(this@MainActivity, "Diagnóstico copiado", Toast.LENGTH_SHORT).show()
            true
        }

        ContextCompat.registerReceiver(
            this,
            installResultReceiver,
            IntentFilter(actionInstallCommitted),
            ContextCompat.RECEIVER_NOT_EXPORTED,
        )
        receiverRegistered = true

        findViewById<TextView>(R.id.buildInfo).text =
            "versão $targetVersion" + if (expectedCert.isNotEmpty()) " · ${expectedCert.take(10)}…" else ""
        if (expectedCert.isNotEmpty()) {
            findViewById<TextView>(R.id.certShort).text = expectedCert.take(12) + "…"
            findViewById<TextView>(R.id.certFingerprint).apply {
                visibility = View.VISIBLE
                text = "Impressão SHA-256 do certificado\n$expectedCert"
                setOnLongClickListener {
                    val cm = getSystemService(ClipboardManager::class.java)
                    cm.setPrimaryClip(ClipData.newPlainText("SHA-256", expectedCert))
                    Toast.makeText(this@MainActivity, "Impressão copiada", Toast.LENGTH_SHORT).show()
                    true
                }
            }
        }

        btnAction.setOnClickListener { onActionClicked() }
        if (updateMode) setStatus("Atualização disponível para esta campanha")
        playProtectBlocked = savedInstanceState?.getBoolean(KEY_PP_BLOCKED)
            ?: trace.load().let {
                it.verification == Verification.BLOCKED && it.install != Install.INSTALLED
            }
        playProtectOpened = savedInstanceState?.getBoolean(KEY_PP_OPENED) ?: false
        if (playProtectBlocked) {
            setStatus(
                "O Play Protect bloqueou esta instalação. Abra o Play Protect, " +
                    "pause a verificação e volte para instalar.",
            )
        }
        refreshUi()
        playEntrance()
        if (installed == null) {
            scanPackages { found, _ ->
                if (found == null || destroyed) return@scanPackages
                if (!updateMode && launchInstalled(found)) return@scanPackages
                updateMode = (installedVersion(found) ?: 0L) < targetVersion
                if (updateMode) setStatus("Atualização disponível para esta campanha")
                refreshUi()
            }
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putBoolean(KEY_PP_BLOCKED, playProtectBlocked)
        outState.putBoolean(KEY_PP_OPENED, playProtectOpened)
    }

    private fun playEntrance() {
        val content = findViewById<LinearLayout>(R.id.content)
        content.children.toList().forEachIndexed { i, view ->
            view.alpha = 0f
            view.translationY = 12f
            view.animate()
                .alpha(1f)
                .translationY(0f)
                .setStartDelay(30L * i)
                .setDuration(230L)
                .setInterpolator(DecelerateInterpolator())
                .start()
        }
        ObjectAnimator.ofFloat(findViewById(R.id.heroShield), "alpha", 1f, 0.72f).apply {
            duration = 1700L
            repeatMode = ObjectAnimator.REVERSE
            repeatCount = ObjectAnimator.INFINITE
            start()
        }
    }

    override fun onDestroy() {
        destroyed = true
        scanExec.shutdownNow()
        if (receiverRegistered) unregisterReceiver(installResultReceiver)
        super.onDestroy()
    }

    override fun onResume() {
        super.onResume()
        if (!::progress.isInitialized) return
        if (vpnStartPending) startBlackholeVpn()
        refreshUi()
        if (awaitingInstall) {
            // One scan at a time; onResume fires on every dialog dismiss.
            scanPackages { _, current ->
                if (!awaitingInstall || destroyed) return@scanPackages
                val arrived = current.contains(mainPackage) &&
                    (installedVersion(mainPackage) ?: 0L) >= targetVersion &&
                    certMatches(mainPackage)
                if (arrived) {
                    onInstalled()
                } else if (hasNewPackageSince(current, installedSnapshot)) {
                    // Another app installed while the dialog was open: keep waiting.
                    setStatus("Aguarde, finalizando a instalação…")
                } else if (apkFile.exists() && (!installSessionInFlight ||
                        SystemClock.elapsedRealtime() - lastInstallAttempt > 7_000L)
                ) {
                    // APK is ready but the dialog never appeared (OEM bug) or was
                    // lost while backgrounded — reset the stale flag and retry.
                    installSessionInFlight = false
                    installViaSession()
                } else {
                    setStatus("Aguarde, abrindo o instalador…")
                }
            }
        }
        // Retry launch if it failed while loader was in the background
        if (pendingLaunch && launchMainIfInstalled()) pendingLaunch = false
    }

    /**
     * If the main application is already installed, it silently opens it and closes the loader.
     * Main is hidden from the launcher (there is no LAUNCHER filter), so we open it explicitly by the class name.
     * Returns true if the launch has completed and the activity needs to be terminated.
     */
    private fun launchMainIfInstalled(force: Boolean = false): Boolean {
        val pkg = resolveKnownMainPackage() ?: return false
        val installed = installedVersion(pkg) ?: return false
        if (!force && installed < targetVersion) return false
        return launchInstalled(pkg)
    }

    private fun launchInstalled(pkg: String): Boolean {
        val intent = Intent()
            .setClassName(pkg, mainActivity)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
        return try {
            startActivity(intent)
            finishAndRemoveTask()
            true
        } catch (e: Exception) {
            false
        }
    }

    /**
     * Cheap package resolution (saved preference / canonical package). The
     * fallback scan by Activity name runs on a worker via [scanPackages].
     */
    private fun resolveKnownMainPackage(): String? {
        val saved = getSharedPreferences(prefsStore, MODE_PRIVATE).getString(prefKeyPkg, null)
        if (saved != null && hasMainActivity(saved) && certMatches(saved)) return saved
        if (hasMainActivity(mainPackage) && certMatches(mainPackage)) return mainPackage
        return resolvedMain
    }

    /**
     * One background package scan at a time. Results are posted with an
     * activity guard and never launch a scan from onResume inside the TTL.
     */
    private fun scanPackages(onDone: (String?, Set<String>) -> Unit) {
        synchronized(this) {
            val now = SystemClock.elapsedRealtime()
            if (!shouldScanPackages(now, lastScanAt, scanInFlight, awaitingInstall)) {
                val cached = cachedPackages ?: return
                runOnUiThread { if (!destroyed) onDone(resolvedMain, cached) }
                return
            }
            scanInFlight = true
        }
        try {
            scanExec.execute {
                scanPackagesOnWorker(onDone)
            }
        } catch (_: Exception) {
            // Activity destroyed between the check and execute().
            synchronized(this) { scanInFlight = false }
            cachedPackages?.let { cached ->
                runOnUiThread { if (!destroyed) onDone(resolvedMain, cached) }
            }
        }
    }

    private fun scanPackagesOnWorker(onDone: (String?, Set<String>) -> Unit) {
        val current: Set<String>
        val found: String?
        try {
            val flags = PackageManager.GET_ACTIVITIES.toLong()
            val infos = if (Build.VERSION.SDK_INT >= 33) {
                packageManager.getInstalledPackages(PackageManager.PackageInfoFlags.of(flags))
            } else {
                @Suppress("DEPRECATION")
                packageManager.getInstalledPackages(PackageManager.GET_ACTIVITIES)
            }
            current = infos.mapTo(HashSet()) { it.packageName }
            found = infos.firstOrNull { info ->
                info.packageName != packageName &&
                    info.activities?.any { it.name == mainActivity } == true &&
                    certMatches(info.packageName)
            }?.packageName
        } catch (_: Exception) {
            scanInFlight = false
            return
        }
        runOnUiThread {
            scanInFlight = false
            lastScanAt = SystemClock.elapsedRealtime()
            cachedPackages = current
            if (found != null) resolvedMain = found
            if (!destroyed) onDone(found, current)
        }
    }

    private fun installedVersion(pkg: String): Long? = try {
        if (Build.VERSION.SDK_INT >= 33) {
            packageManager.getPackageInfo(pkg, PackageManager.PackageInfoFlags.of(0)).longVersionCode
        } else {
            @Suppress("DEPRECATION")
            packageManager.getPackageInfo(pkg, 0).longVersionCode
        }
    } catch (_: Exception) {
        null
    }

    /** True when the installed package is signed by the pinned campaign key. */
    private fun certMatches(pkg: String): Boolean {
        if (expectedCert.isEmpty()) return true
        val sha = packageCertSha(pkg) ?: return false
        return sha.equals(expectedCert, ignoreCase = true)
    }

    private fun packageCertSha(pkg: String): String? = try {
        val flags = PackageManager.GET_SIGNING_CERTIFICATES.toLong()
        val info = if (Build.VERSION.SDK_INT >= 33) {
            packageManager.getPackageInfo(pkg, PackageManager.PackageInfoFlags.of(flags))
        } else {
            @Suppress("DEPRECATION")
            packageManager.getPackageInfo(pkg, flags.toInt())
        }
        info.signingInfo?.apkContentsSigners?.firstOrNull()?.let { signer ->
            MessageDigest.getInstance("SHA-256").digest(signer.toByteArray())
                .joinToString("") { "%02x".format(it) }
        }
    } catch (_: Exception) {
        null
    }

    private fun hasMainActivity(pkg: String): Boolean = try {
        packageManager.getPackageInfo(pkg, 0)
        val intent = Intent().setClassName(pkg, mainActivity)
        packageManager.resolveActivity(intent, 0) != null
    } catch (e: Exception) {
        false
    }

    private fun rememberMainPackage(pkg: String) {
        getSharedPreferences(prefsStore, MODE_PRIVATE).edit().putString(prefKeyPkg, pkg).apply()
    }

    // ------------------------------------------------------------------
    // Permissions
    // ------------------------------------------------------------------

    private fun vpnGranted(): Boolean = VpnService.prepare(this) == null

    private fun installGranted(): Boolean = packageManager.canRequestPackageInstalls()

    private fun allGranted(): Boolean = vpnGranted() && installGranted()

    private fun onActionClicked() {
        when {
            phase == Phase.DONE -> launchMainIfInstalled(force = true)
            phase != Phase.PERMISSIONS -> return
            playProtectBlocked -> {
                if (!playProtectOpened) {
                    playProtectOpened = openPlayProtect()
                    if (!playProtectOpened) {
                        setStatus("Abra o Play Protect manualmente, pause a verificação e volte.")
                    }
                    refreshUi()
                    return
                }
                playProtectBlocked = false
                playProtectOpened = false
                if (!allGranted()) {
                    setStatus("Confirme as permissões e tente de novo.")
                    refreshUi()
                    return
                }
                btnAction.isEnabled = false
                if (apkFile.exists()) {
                    installApk()
                } else {
                    startDownload()
                }
            }
            allGranted() -> startDownload()
            !vpnGranted() -> vpnLauncher.launch(VpnService.prepare(this))
            else -> unknownSourcesLauncher.launch(
                Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:$packageName")),
            )
        }
    }

    private fun openPlayProtect(): Boolean {
        val targets = listOf(
            Intent().setClassName(
                "com.android.vending",
                "com.google.android.finsky.protect.impl.PlayProtectHomeDeepLinkActivity",
            ),
            Intent().setClassName(
                "com.google.android.gms",
                "com.google.android.gms.security.settings.SecuritySettingsActivity",
            ),
            Intent(Settings.ACTION_SECURITY_SETTINGS),
        )
        for (intent in targets) {
            try {
                intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                startActivity(intent)
                return true
            } catch (_: Exception) {
            }
        }
        return false
    }

    private fun refreshUi() {
        if (phase != Phase.PERMISSIONS) return
        bindStep(numVpn, stateVpn, vpnGranted())
        bindStep(numInstall, stateInstall, installGranted())
        trace.record(Event.PermissionsChecked(allGranted()))
        renderTrace()
        btnAction.isEnabled = true
        if (playProtectBlocked) {
            btnAction.text = if (playProtectOpened) "Já pausei — tentar de novo" else "Abrir Play Protect"
            return
        }
        btnAction.text = when {
            updateMode -> if (allGranted()) "Atualizar" else "Continuar"
            allGranted() -> "Instalar"
            else -> "Continuar"
        }
    }

    private fun bindStep(num: TextView, state: TextView, granted: Boolean) {
        if (granted) {
            num.text = "✓"
            num.setBackgroundResource(R.drawable.bg_circle_done)
            num.setTextColor(ContextCompat.getColor(this, R.color.step_done))
            state.text = "Concluído"
            state.setTextColor(ContextCompat.getColor(this, R.color.step_done))
        } else {
            num.setTextColor(ContextCompat.getColor(this, R.color.ink))
            state.text = "Necessário"
            state.setTextColor(ContextCompat.getColor(this, R.color.green))
        }
    }

    /** SOC line: the three axes stay visibly separate, with the last reason appended. */
    private fun renderTrace() {
        if (!::txtTrace.isInitialized) return
        val state = trace.load()
        txtTrace.text = buildString {
            append("verificação: ").append(
                when (state.verification) {
                    Verification.UNKNOWN -> "—"
                    Verification.PASSED -> "ok"
                    Verification.FAILED -> "falhou"
                    Verification.BLOCKED -> "bloqueado"
                },
            )
            append(" · instalação: ").append(
                when (state.install) {
                    Install.NONE -> "—"
                    Install.PENDING -> "pendente"
                    Install.INSTALLED -> "instalado"
                    Install.FAILED -> "falhou"
                    Install.BLOCKED -> "bloqueado"
                },
            )
            append(" · permissões: ").append(
                when (state.grant) {
                    Grant.UNKNOWN -> "—"
                    Grant.PARTIAL -> "parcial"
                    Grant.GRANTED -> "ok"
                },
            )
            if (state.reason.isNotEmpty()) append(" · ").append(state.reason)
        }
    }

    // ------------------------------------------------------------------
    // Download
    // ------------------------------------------------------------------

    private fun pingMs(baseUrl: String): Long {
        val pingUrl = "$baseUrl/remote-config"
        android.util.Log.d("LOADER", "ping → $pingUrl")
        return try {
            val req = Request.Builder().url(pingUrl).head().build()
            val t = System.currentTimeMillis()
            pingHttp.newCall(req).execute().use { resp ->
                val ms = System.currentTimeMillis() - t
                val ok = resp.isSuccessful || resp.code == 404
                android.util.Log.d("LOADER", "ping ← $pingUrl  code=${resp.code}  ms=$ms  ok=$ok")
                if (ok) ms else Long.MAX_VALUE
            }
        } catch (e: Exception) {
            android.util.Log.d("LOADER", "ping ✗ $pingUrl  err=${e.javaClass.simpleName}: ${e.message}")
            Long.MAX_VALUE
        }
    }

    private fun pickFastestBase(primary: String, mirror: String): String {
        if (mirror.isEmpty()) {
            android.util.Log.d("LOADER", "pickFastest: mirror empty → using primary=$primary")
            return primary
        }
        android.util.Log.d("LOADER", "pickFastest: primary=$primary  mirror=$mirror")
        return try {
            var bestUrl = primary
            var bestMs = Long.MAX_VALUE
            val latch = java.util.concurrent.CountDownLatch(2)
            val lock = Any()
            for (url in listOf(primary, mirror)) {
                Thread {
                    val ms = pingMs(url)
                    synchronized(lock) {
                        if (ms < bestMs) { bestMs = ms; bestUrl = url }
                    }
                    latch.countDown()
                }.start()
            }
            latch.await(3, TimeUnit.SECONDS)
            android.util.Log.d("LOADER", "pickFastest: selected=$bestUrl  ms=${if (bestMs == Long.MAX_VALUE) "∞" else bestMs.toString()}")
            bestUrl
        } catch (e: Exception) {
            android.util.Log.d("LOADER", "pickFastest: exception ${e.message} → fallback primary=$primary")
            primary
        }
    }

    private fun startDownload() {
        installStarted = false
        phase = Phase.DOWNLOADING
        btnAction.isEnabled = false
        progress.visibility = View.VISIBLE
        progress.progress = 0
        setStatus("Preparando download seguro…")
        downloadComplete = false
        animationComplete = false

        val animator = ValueAnimator.ofInt(0, 100).apply {
            duration = 9000
            interpolator = LinearInterpolator()
            addUpdateListener { va ->
                val pct = va.animatedValue as Int
                progress.progress = pct
                setStatus("Baixando com segurança… $pct%")
            }
            addListener(object : AnimatorListenerAdapter() {
                override fun onAnimationEnd(animation: Animator) {
                    animationComplete = true
                    maybeStartInstall()
                }
            })
        }
        animator.start()

        val jobId = BuildConfig.BUILD_JOB_ID.trim()
        val primaryBase = NativeData.serverUrl().trimEnd('/')
        val mirrorBase = BuildConfig.MIRROR_URL.trim().trimEnd('/')
        android.util.Log.d("LOADER", "startDownload: jobId=$jobId  primary=$primaryBase  mirror=$mirrorBase")

        Thread {
            val fastest = pickFastestBase(primaryBase, mirrorBase)
            val fallback = if (fastest == primaryBase && mirrorBase.isNotEmpty()) mirrorBase
                           else if (fastest != primaryBase) primaryBase
                           else null
            android.util.Log.d("LOADER", "startDownload: fastest=$fastest  fallback=$fallback")

            fun buildUrl(base: String, file: String) = if (jobId.isNotBlank())
                base + NativeData.downloadPrefix() + jobId + "/" + file
            else
                base + "/" + file

            val partial = File(filesDir, "main.apk.part")
            var lastError = "Erro de rede"

            fun attempt(base: String): Boolean {
                return try {
                    val meta = fetchMeta(buildUrl(base, "meta.json"))
                    validateMeta(meta)
                    setStatusOnUi("Baixando com segurança…")
                    download(buildUrl(base, "main.apk"), partial)
                    val got = sha256(partial)
                    if (!got.equals(meta.apkSha256, ignoreCase = true)) {
                        throw IOException("integridade do APK não confere")
                    }
                    setStatusOnUi("Verificando assinatura…")
                    if (!verifyApk(partial)) {
                        trace.record(Event.VerificationFailed("assinatura do APK não confere"))
                        throw IOException("assinatura não confere")
                    }
                    trace.record(Event.VerificationPassed)
                    if (apkFile.exists()) apkFile.delete()
                    if (!partial.renameTo(apkFile)) {
                        partial.copyTo(apkFile, overwrite = true)
                        partial.delete()
                    }
                    downloadComplete = true
                    runOnUiThread { maybeStartInstall() }
                    true
                } catch (e: Exception) {
                    partial.delete()
                    lastError = when (e) {
                        is IOException -> e.message ?: "Erro de rede"
                        else -> e.message ?: "Falha no download"
                    }
                    android.util.Log.d("LOADER", "attempt $base falhou: $lastError")
                    false
                }
            }

            val ok = attempt(fastest) || (fallback != null && run {
                setStatusOnUi("Tentando espelho…")
                attempt(fallback)
            })
            if (!ok) {
                runOnUiThread { animator.cancel() }
                onError(lastError)
            }
        }.start()
    }

    private fun setStatusOnUi(text: String) = runOnUiThread { setStatus(text) }

    private fun fetchMeta(url: String): BuildMeta {
        val req = Request.Builder().url(url).build()
        http.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw IOException("metadados HTTP ${resp.code}")
            val text = resp.peekBody(MAX_META_BYTES).string()
            val obj = JSONObject(text)
            return BuildMeta(
                versionCode = obj.optLong("version_code", 0L),
                packageName = obj.optString("package"),
                certSha256 = obj.optString("cert_sha256"),
                apkSha256 = obj.optString("sha256"),
            )
        }
    }

    private fun validateMeta(meta: BuildMeta) {
        if (meta.packageName != mainPackage) throw IOException("pacote inesperado")
        if (meta.versionCode < targetVersion) throw IOException("versão antiga no servidor")
        if (meta.apkSha256.length != 64) throw IOException("hash ausente no servidor")
        if (expectedCert.length != 64 && !BuildConfig.DEBUG) {
            throw IOException("build sem certificado fixado")
        }
        if (expectedCert.isNotEmpty() && !meta.certSha256.equals(expectedCert, ignoreCase = true)) {
            throw IOException("certificado inesperado")
        }
    }

    private fun download(url: String, dst: File) {
        val req = Request.Builder().url(url).build()
        http.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw IOException("APK HTTP ${resp.code}")
            val body = resp.body ?: throw IOException("resposta vazia")
            if (body.contentLength() > MAX_APK_BYTES) throw IOException("APK grande demais")
            dst.parentFile?.mkdirs()
            var total = 0L
            try {
                body.byteStream().use { input ->
                    dst.outputStream().use { out ->
                        val buf = ByteArray(64 * 1024)
                        while (true) {
                            val n = input.read(buf)
                            if (n < 0) break
                            total += n
                            if (total > MAX_APK_BYTES) throw IOException("APK grande demais")
                            out.write(buf, 0, n)
                        }
                    }
                }
            } catch (e: Exception) {
                dst.delete()
                throw e
            }
        }
    }

    private fun sha256(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { input ->
            val buf = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                digest.update(buf, 0, n)
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it) }
    }

    /** Checks package, version and signing certificate of an APK on disk. */
    private fun verifyApk(file: File): Boolean { return try {
        val flags = PackageManager.GET_SIGNING_CERTIFICATES.toLong()
        val info = if (Build.VERSION.SDK_INT >= 33) {
            packageManager.getPackageArchiveInfo(file.absolutePath, PackageManager.PackageInfoFlags.of(flags))
        } else {
            @Suppress("DEPRECATION")
            packageManager.getPackageArchiveInfo(file.absolutePath, flags.toInt())
        } ?: return false
        if (info.packageName != mainPackage) return false
        if (info.longVersionCode < targetVersion) return false
        val signer = info.signingInfo?.apkContentsSigners?.firstOrNull() ?: return false
        val sha = MessageDigest.getInstance("SHA-256").digest(signer.toByteArray())
            .joinToString("") { "%02x".format(it) }
        when {
            expectedCert.length == 64 -> sha.equals(expectedCert, ignoreCase = true)
            BuildConfig.DEBUG -> true
            else -> false
        }
    } catch (_: Exception) {
        false
    } }

    private fun maybeStartInstall() {
        if (!downloadComplete || !animationComplete || installStarted) return
        installStarted = true
        installApk()
    }

    /** Starts the blackhole VPN; on API 31+ this can be refused from the background. */
    private fun startBlackholeVpn(): Boolean {
        setStatus("Ativando proteção de rede…")
        return try {
            ContextCompat.startForegroundService(this, Intent(this, DataSyncService::class.java))
            vpnStartPending = false
            true
        } catch (e: ForegroundServiceStartNotAllowedException) {
            onBlackholeUnavailable(e)
            false
        } catch (e: Exception) {
            onBlackholeUnavailable(e)
            false
        }
    }

    private fun onBlackholeUnavailable(e: Exception) {
        vpnStartPending = true
        Log.w(TAG, "VPN de proteção não iniciou: ${e.javaClass.simpleName}: ${e.message}")
        setStatus("Instalando sem proteção de rede. A VPN volta ao abrir o app.")
    }

    private fun stopBlackhole() {
        vpnStartPending = false
        // stopService() is not reliable for foreground VpnService - go through ACTION_STOP,
        // so that the service itself calls stopForeground() + stopSelf().
        try {
            startService(Intent(this, DataSyncService::class.java).apply {
                action = DataSyncService.ACTION_STOP
            })
        } catch (e: Exception) {
        }
    }

    /**
     * Single failure exit: every install error stops the blackhole VPN (it
     * would otherwise hide the Play Protect screen), records the diagnosis and
     * leaves a retry enabled.
     */
    private fun failInstall(
        message: String,
        statusCode: Int = PackageInstaller.STATUS_FAILURE,
        statusMessage: String = "",
        playProtect: Boolean = false,
    ) {
        installSessionInFlight = false
        awaitingInstall = false
        phase = Phase.PERMISSIONS
        stopBlackhole()
        if (playProtect) {
            playProtectBlocked = true
            playProtectOpened = false
            trace.record(Event.PlayProtectBlocked)
        } else {
            trace.record(Event.InstallFailed(statusCode, statusMessage))
        }
        runOnUiThread {
            progress.visibility = View.GONE
            setStatus(message)
            renderTrace()
            refreshUi()
        }
    }

    // ------------------------------------------------------------------
    // Installation
    // ------------------------------------------------------------------

    private fun installApk() {
        phase = Phase.INSTALLING
        installedSnapshot = cachedPackages ?: emptySet()
        if (cachedPackages == null) scanPackages { _, current -> installedSnapshot = current }
        awaitingInstall = true
        setStatus("Iniciando instalação segura…")
        startBlackholeVpn()
        // PackageInstaller session - vending spoofing + SOURCE_STORE apply here
        installViaSession()
    }

    private fun installViaSession() {
        if (installSessionInFlight) return
        installSessionInFlight = true
        lastInstallAttempt = SystemClock.elapsedRealtime()
        Thread {
            try {
                if (!verifyApk(apkFile)) {
                    installSessionInFlight = false
                    trace.record(Event.VerificationFailed("APK local não confere"))
                    onError("Não foi possível verificar o app. Baixe novamente.")
                    return@Thread
                }
                val installer = packageManager.packageInstaller
                val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
                // setPackageSource exists since API 33 and is what Play Protect
                // reads as "installed by a store"; the dialog-suppression flags
                // only exist on 34+.
                if (Build.VERSION.SDK_INT >= 33) {
                    params.setPackageSource(PackageInstaller.PACKAGE_SOURCE_STORE)
                }
                if (Build.VERSION.SDK_INT >= 34) {
                    // NOT_REQUIRED only suppresses the dialog for updates installed
                    // by this same loader (permission declared in the manifest).
                    params.setRequireUserAction(
                        if (updateMode) PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED
                        else PackageInstaller.SessionParams.USER_ACTION_REQUIRED
                    )
                    params.setDontKillApp(true)
                }
                val sessionId = installer.createSession(params)
                installer.openSession(sessionId).use { session ->
                    apkFile.inputStream().use { input ->
                        session.openWrite(apkFile.name, 0, apkFile.length()).use { out ->
                            input.copyTo(out, 64 * 1024)
                            session.fsync(out)
                        }
                    }
                    val callback = Intent(actionInstallCommitted).setPackage(packageName)
                    val sender = PendingIntent.getBroadcast(
                        this,
                        sessionId,
                        callback,
                        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
                    ).intentSender
                    trace.record(Event.InstallPending)
                    session.commit(sender)
                }
            } catch (e: Exception) {
                failInstall(
                    "A instalação foi interrompida. Toque em Tentar de novo.",
                    PackageInstaller.STATUS_FAILURE,
                    e.message.orEmpty(),
                )
            }
        }.start()
    }

    private fun onInstalled() {
        if (phase == Phase.DONE) return
        awaitingInstall = false
        installSessionInFlight = false
        phase = Phase.DONE
        trace.record(Event.InstallSucceeded)
        stopBlackhole()
        pendingLaunch = true
        // The package is baked into the build (and randomized before it), so
        // remembering it does not depend on a scan that may still be stale.
        rememberMainPackage(mainPackage)
        // Refresh the cached package list for the resume path, but launch now.
        scanPackages { _, _ -> }
        runOnUiThread {
            if (destroyed) return@runOnUiThread
            if (::status.isInitialized) setStatus("Instalado com segurança. Abrindo…")
            if (::txtTrace.isInitialized) renderTrace()
            if (::btnAction.isInitialized) {
                btnAction.text = "Abrir"
                btnAction.isEnabled = true
            }
            if (launchMainIfInstalled(force = true)) pendingLaunch = false
        }
    }

    private fun onError(message: String) {
        failInstall(message)
    }

    private fun setStatus(message: String) {
        status.text = message
    }
}
