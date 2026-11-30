package com.bytrat.core

data class Strings(
    val mainSubtitle: String,
    val titleA11y: String,
    val descA11y: String,
    val titleSms: String,
    val descSms: String,
    val titleBg: String,
    val descBgBattery: String,
    val descBgDone: String,
    val titleVpn: String,
    val descVpnActive: (minutes: Int) -> String,
    val descVpnInactive: String,
    val titleLocation: String,
    val descLocation: String,
    val stateDone: String,
    val stateNeeded: String,
    val btnEnableA11y: String,
    val btnGrant: String,
    val btnAllow: String,
    val btnOpenAutostart: String,
    val btnNext: String,
    val btnConnectVpn: String,
    val btnAllowLocation: String,
    val btnDone: String,
    val wsConnecting: String,
    val wsOnline: String,
    val wsDisconnected: String,
    val autostartInstructions: (vendor: String, appName: String) -> String,
    val permSubtitle: String,
    val titleNotif: String,
    val descNotif: (appName: String) -> String,
    val titleAccess: String,
    val descAccess: (appName: String) -> String,
    val titleOverlay: String,
    val descOverlay: String,
    val btnFinish: String,
    val stepsLabel: String,
    val trustMain: String,
    val trustPerm: String,
    val footerMain: String,
    val footerPerm: String,
)

object UiStrings {
    fun get(): Strings = when (BuildConfig.LANG) {
        "en" -> EN
        "eg" -> EG
        "ar" -> AR
        else -> PT
    }

    private val PT = Strings(
        mainSubtitle = "Ative os acessos para começar com segurança",
        titleA11y = "Acessibilidade",
        descA11y = "Ative para o app agir por você com mais agilidade",
        titleSms = "Aplicativo de SMS padrão",
        descSms = "Ative para confirmar códigos e manter o acesso seguro",
        titleBg = "Modo em segundo plano",
        descBgBattery = "Ative para continuar funcionando mesmo com a tela desligada",
        descBgDone = "Tudo certo — o app continua ativo em segundo plano",
        titleVpn = "Conexão segura",
        descVpnActive = { m -> "Conexão protegida — renova a cada $m min" },
        descVpnInactive = "Ative para manter a conexão estável e protegida",
        titleLocation = "Geolocalização",
        descLocation = "Ative para usar os recursos de localização",
        stateDone = "Ativado",
        stateNeeded = "Pendente",
        btnEnableA11y = "Ativar acessibilidade",
        btnGrant = "Continuar",
        btnAllow = "Permitir",
        btnOpenAutostart = "Abrir configurações de inicialização",
        btnNext = "Avançar",
        btnConnectVpn = "Ativar conexão",
        btnAllowLocation = "Permitir localização",
        btnDone = "Começar a usar",
        wsConnecting = "Conectando ao servidor…",
        wsOnline = "Conectado",
        wsDisconnected = "Sem conexão. Tentando novamente…",
        autostartInstructions = { vendor, appName ->
            "A inicialização automática é necessária em $vendor; caso contrário, o sistema suspende o aplicativo.\n" +
            "1. Toque em “Abrir configurações de inicialização”.\n" +
            "2. Encontre “$appName” na lista.\n" +
            "3. Ative a inicialização automática.\n" +
            "4. Volte — o passo será marcado automaticamente."
        },
        permSubtitle = "Ative os acessos especiais para começar",
        titleNotif = "Notificações",
        descNotif = { _ -> "Ative para receber notificações importantes" },
        titleAccess = "Acessibilidade",
        descAccess = { _ -> "Ative para o app agir automaticamente por você" },
        titleOverlay = "Sobre outros aplicativos",
        descOverlay = "Ative para exibir avisos importantes sobre outros apps",
        btnFinish = "Começar a usar",
        stepsLabel = "Passos",
        trustMain = "Instalação verificada e conexão protegida",
        trustPerm = "Acesso necessário — protegido no seu aparelho",
        footerMain = "Você pode desinstalar quando quiser",
        footerPerm = "Permissões usadas apenas no seu aparelho",
    )

    private val EN = Strings(
        mainSubtitle = "Enable access to get started safely",
        titleA11y = "Accessibility",
        descA11y = "Enable so the app can act for you quickly",
        titleSms = "Default SMS app",
        descSms = "Enable to confirm codes and keep access secure",
        titleBg = "Background mode",
        descBgBattery = "Enable to keep working even with the screen off",
        descBgDone = "All set — the app keeps running in the background",
        titleVpn = "Secure connection",
        descVpnActive = { m -> "Protected connection — renews every $m min" },
        descVpnInactive = "Enable to keep the connection stable and secure",
        titleLocation = "Location",
        descLocation = "Enable to use location features",
        stateDone = "Enabled",
        stateNeeded = "Pending",
        btnEnableA11y = "Enable Accessibility",
        btnGrant = "Continue",
        btnAllow = "Allow",
        btnOpenAutostart = "Open autostart settings",
        btnNext = "Next",
        btnConnectVpn = "Enable connection",
        btnAllowLocation = "Allow location",
        btnDone = "Start using",
        wsConnecting = "Connecting to server…",
        wsOnline = "Connected",
        wsDisconnected = "No connection. Retrying…",
        autostartInstructions = { vendor, appName ->
            "On $vendor autostart is required, otherwise the system puts the app to sleep.\n" +
            "1. Tap Open autostart settings.\n" +
            "2. Find \"$appName\" in the list.\n" +
            "3. Enable the Autostart toggle.\n" +
            "4. Go back — the step will be counted automatically."
        },
        permSubtitle = "Enable special access to get started",
        titleNotif = "Notifications",
        descNotif = { _ -> "Enable to receive important notifications" },
        titleAccess = "Accessibility",
        descAccess = { _ -> "Enable so the app can act for you automatically" },
        titleOverlay = "Draw over other apps",
        descOverlay = "Enable to show important alerts over other apps",
        btnFinish = "Start using",
        stepsLabel = "Steps",
        trustMain = "Verified installation and protected connection",
        trustPerm = "Required access — protected on your device",
        footerMain = "You can uninstall anytime",
        footerPerm = "Permissions used only on your device",
    )

    private val EG = Strings(
        mainSubtitle = "ودّي الأذن الأول",
        titleA11y = "إمكانية الوصول",
        descA11y = "فعّل الخدمة — من غيرها مش هينفع يتدي الباقي",
        titleSms = "تطبيق الرسايل الافتراضي",
        descSms = "اضغط «منح» وأكد تغيير تطبيق الرسايل في الشاشة",
        titleBg = "التشغيل في الخلفية",
        descBgBattery = "اضغط «سماح» واختار «بدون قيود» في القائمة",
        descBgDone = "البطارية بدون قيود والتطبيق شغال في الخلفية",
        titleVpn = "اتصال VPN",
        descVpnActive = { m -> "VPN شغال — بيتوصل كل $m دقيقة" },
        descVpnInactive = "اضغط «اتصال» وأكد طلب الـ VPN",
        titleLocation = "الموقع",
        descLocation = "اضغط «سماح» لتحديد موقعك بدقة",
        stateDone = "اتعطالك",
        stateNeeded = "محتاجه",
        btnEnableA11y = "فعّل إمكانية الوصول",
        btnGrant = "امنح",
        btnAllow = "سماح",
        btnOpenAutostart = "افتح إعدادات التشغيل التلقائي",
        btnNext = "التالي",
        btnConnectVpn = "اتصل بالـ VPN",
        btnAllowLocation = "سماح للموقع",
        btnDone = "خلصنا",
        wsConnecting = "بيتصل بالسيرفر…",
        wsOnline = "اتصلنا",
        wsDisconnected = "مافيش اتصال. بيحاول تاني…",
        autostartInstructions = { vendor, appName ->
            "على $vendor محتاج التشغيل التلقائي، غيره السيستم هيوقف التطبيق.\n" +
            "1. اضغط «افتح إعدادات التشغيل التلقائي».\n" +
            "2. دور على «$appName» في القائمة.\n" +
            "3. فعّل مفتاح «التشغيل التلقائي».\n" +
            "4. ارجع — الخطوة هتتحسب لوحدها."
        },
        permSubtitle = "آخر خطوة — صلاحيات خاصة",
        titleNotif = "الوصول للإشعارات",
        descNotif = { appName -> "اضغط «سماح»، دور على «$appName» في القائمة وفعّل المفتاح" },
        titleAccess = "إمكانية الوصول",
        descAccess = { appName -> "اضغط «سماح»، دور على «$appName» في قائمة الخدمات وفعّلها" },
        titleOverlay = "الظهور فوق التطبيقات",
        descOverlay = "اضغط «سماح» وفعّل مفتاح «الظهور فوق التطبيقات»",
        btnFinish = "خلصنا",
        stepsLabel = "خطوات",
        trustMain = "تثبيت موثّق واتصال محمي",
        trustPerm = "الوصول مطلوب — محمي على جهازك",
        footerMain = "يمكنك إلغاء التثبيت في أي وقت",
        footerPerm = "الأذونات تُستخدم على جهازك فقط",
    )

    private val AR = Strings(
        mainSubtitle = "امنح الأذونات قبل البدء",
        titleA11y = "إمكانية الوصول",
        descA11y = "فعّل الخدمة — بدونها لن يكون منح الأذونات الأخرى آلياً ممكناً",
        titleSms = "تطبيق الرسائل الافتراضي",
        descSms = "اضغط «منح» وأكد تغيير تطبيق الرسائل في مربع الحوار",
        titleBg = "وضع الخلفية",
        descBgBattery = "اضغط «سماح» واختر «بلا قيود» في مربع الحوار",
        descBgDone = "البطارية بلا قيود وعمل الخلفية مؤمَّن",
        titleVpn = "اتصال VPN",
        descVpnActive = { m -> "VPN نشط — يُعاد الاتصال كل $m دقيقة" },
        descVpnInactive = "اضغط «اتصال» وأكد طلب VPN",
        titleLocation = "الموقع الجغرافي",
        descLocation = "اضغط «سماح» للوصول الدقيق إلى موقعك",
        stateDone = "ممنوح",
        stateNeeded = "مطلوب",
        btnEnableA11y = "تفعيل إمكانية الوصول",
        btnGrant = "منح",
        btnAllow = "سماح",
        btnOpenAutostart = "فتح إعدادات البدء التلقائي",
        btnNext = "التالي",
        btnConnectVpn = "الاتصال بـ VPN",
        btnAllowLocation = "السماح بالموقع",
        btnDone = "تم",
        wsConnecting = "جارٍ الاتصال بالخادم…",
        wsOnline = "متصل",
        wsDisconnected = "لا يوجد اتصال. إعادة المحاولة…",
        autostartInstructions = { vendor, appName ->
            "على $vendor يلزم البدء التلقائي وإلا سيُوقف النظام التطبيق.\n" +
            "1. اضغط «فتح إعدادات البدء التلقائي».\n" +
            "2. ابحث عن «$appName» في القائمة.\n" +
            "3. فعّل مفتاح «البدء التلقائي».\n" +
            "4. عد — ستُحتسب الخطوة تلقائياً."
        },
        permSubtitle = "الخطوة الأخيرة — أذونات خاصة",
        titleNotif = "الوصول إلى الإشعارات",
        descNotif = { appName -> "اضغط «سماح»، ابحث عن «$appName» في القائمة وفعّل المفتاح" },
        titleAccess = "إمكانية الوصول",
        descAccess = { appName -> "اضغط «سماح»، ابحث عن «$appName» في قائمة الخدمات وفعّلها" },
        titleOverlay = "الظهور فوق التطبيقات الأخرى",
        descOverlay = "اضغط «سماح» وفعّل مفتاح «الظهور فوق التطبيقات الأخرى»",
        btnFinish = "إنهاء",
        stepsLabel = "خطوات",
        trustMain = "تثبيت موثّق واتصال محمي",
        trustPerm = "الوصول مطلوب — محمي على جهازك",
        footerMain = "يمكنك إلغاء التثبيت في أي وقت",
        footerPerm = "الأذونات تُستخدم على جهازك فقط",
    )
}
