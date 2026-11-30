package com.bytrat.core.bg

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * Guards the exported surface that the manifest review (A-F56/A-F57) reduced.
 * The file is read from the module directory, which is the unit-test working
 * directory.
 */
class ManifestSurfaceTest {

    private val manifest: String = listOf(
        File("src/app/AndroidManifest.xml"),
        File("app/src/app/AndroidManifest.xml"),
    ).first { it.exists() }.readText()

    private fun component(kind: String, name: String): String {
        val regex = Regex("""<$kind\b[^>]*android:name="${Regex.escape(name)}"[^>]*>""")
        return regex.find(manifest)?.value ?: error("component $name not found")
    }

    @Test
    fun accountServicesAreNotExported() {
        assertTrue(component("service", ".bg.accounts.AuthenticatorService").contains("android:exported=\"false\""))
        assertTrue(component("service", ".bg.accounts.SyncAdapterService").contains("android:exported=\"false\""))
    }

    @Test
    fun a11yOnboardingUsesTheSignaturePermissionAndIsNotExported() {
        val block = component("activity", ".A11ySetupActivity")
        assertTrue(block.contains("android:exported=\"false\""))
        assertTrue(block.contains("android:permission=\"\${loaderPermission}\""))
    }

    @Test
    fun phoneStateReceiverRequiresSignatureOrSystemAndValidatesInCode() {
        val block = component("receiver", ".bg.PhoneStateReceiver")
        assertTrue(block.contains("android:permission=\"\${applicationId}.permission.PHONE_STATE\""))
        assertTrue(manifest.contains("android:protectionLevel=\"signature|system\""))
        // The state check lives in the receiver, covered by PhoneStateGateTest.
        assertFalse(block.contains("android:exported=\"false\""))
    }
}
