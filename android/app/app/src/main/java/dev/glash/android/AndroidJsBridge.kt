package dev.glash.android

import android.webkit.JavascriptInterface
import org.json.JSONObject
import java.lang.ref.WeakReference

class AndroidJsBridge(host: Host) {

    interface Host {
        fun onJsToggleVpn()
        fun onJsOpenAppBypass()
        fun onJsOpenNativeSettings()
        fun onJsSyncTheme(theme: String)
        fun onJsHaptic(kind: String)
        fun onJsInstallApk(path: String)
    }

    private val hostRef = WeakReference(host)

    @JavascriptInterface
    fun getVpnStateJson(): String = buildVpnStateJson()

    @JavascriptInterface
    fun toggleVpn() {
        hostRef.get()?.onJsToggleVpn()
    }

    @JavascriptInterface
    fun openAppBypass() {
        hostRef.get()?.onJsOpenAppBypass()
    }

    @JavascriptInterface
    fun openNativeSettings() {
        hostRef.get()?.onJsOpenNativeSettings()
    }

    @JavascriptInterface
    fun syncTheme(theme: String) {
        hostRef.get()?.onJsSyncTheme(theme)
    }

    @JavascriptInterface
    fun haptic(kind: String) {
        hostRef.get()?.onJsHaptic(kind)
    }

    @JavascriptInterface
    fun installApk(path: String) {
        hostRef.get()?.onJsInstallApk(path)
    }

    companion object {
        const val JS_NAME = "GlashAndroid"
        const val SYNC_THEME_JS =
            "(function(){var t=document.documentElement.getAttribute('data-theme')||'light';" +
                "if(window.GlashAndroid&&window.GlashAndroid.syncTheme)window.GlashAndroid.syncTheme(t);})();"

        fun buildVpnStateJson(vpn: VpnRuntimeState = VpnClientState.vpnState.value): String {
            val prefs = GlashApp.instance.prefs
            val statusStr = when (vpn.status) {
                VpnStatus.RUNNING -> "running"
                VpnStatus.STARTING -> "starting"
                VpnStatus.ERROR -> "error"
                VpnStatus.STOPPED -> "stopped"
            }
            return JSONObject()
                .put("status", statusStr)
                .put("rxBytesPerSec", vpn.rxBytesPerSec)
                .put("txBytesPerSec", vpn.txBytesPerSec)
                .put("errorMessage", vpn.errorMessage)
                .put("splitCount", prefs.selectedPackageCount)
                .put("splitMode", prefs.splitMode)
                .toString()
        }
    }
}
