package dev.glash.android

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import android.os.Build
import java.io.File
import java.lang.ref.WeakReference

class GlashApp : Application() {
    interface UiTrimListener {
        fun onUiTrimMemory()
    }

    var isVpnProcess: Boolean = false
        private set

    val prefs: GlashPrefs by lazy { GlashPrefs(this) }

    private var _daemon: DaemonController? = null
    val daemon: DaemonController
        get() {
            check(isVpnProcess) { "DaemonController is only available in the :vpn process" }
            return _daemon ?: synchronized(this) {
                _daemon ?: DaemonController(this).also { _daemon = it }
            }
        }

    @Volatile
    private var uiTrimListenerRef: WeakReference<UiTrimListener>? = null

    override fun onCreate() {
        super.onCreate()
        instance = this
        isVpnProcess = resolveProcessName().endsWith(":vpn")
        if (isVpnProcess) {
            _daemon = DaemonController(this)
            createNotificationChannels()
        } else {
            // Initialize UI prefs eagerly only in the UI process.
            prefs
        }
    }

    fun registerUiTrimListener(listener: UiTrimListener?) {
        uiTrimListenerRef = listener?.let { WeakReference(it) }
    }

    @Suppress("DEPRECATION")
    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        if (isVpnProcess) {
            if (level >= TRIM_MEMORY_BACKGROUND ||
                level == TRIM_MEMORY_RUNNING_LOW ||
                level == TRIM_MEMORY_RUNNING_CRITICAL
            ) {
                _daemon?.triggerTrimAsync()
            }
            return
        }

        if (level >= TRIM_MEMORY_UI_HIDDEN ||
            level == TRIM_MEMORY_RUNNING_LOW ||
            level == TRIM_MEMORY_RUNNING_CRITICAL
        ) {
            AppBypassListAdapter.clearIconCache()
            uiTrimListenerRef?.get()?.onUiTrimMemory()
        }
    }

    override fun onLowMemory() {
        super.onLowMemory()
        if (isVpnProcess) {
            _daemon?.triggerTrimAsync()
        } else {
            AppBypassListAdapter.clearIconCache()
            uiTrimListenerRef?.get()?.onUiTrimMemory()
        }
    }

    private fun resolveProcessName(): String {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            return getProcessName()
        }
        runCatching {
            File("/proc/self/cmdline").readText(Charsets.UTF_8).trim('\u0000', ' ', '\n', '\r')
        }.getOrNull()?.takeIf { it.isNotEmpty() }?.let { return it }
        return packageName
    }

    private fun createNotificationChannels() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                VPN_CHANNEL_ID,
                getString(R.string.vpn_channel_name),
                NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = getString(R.string.vpn_channel_desc)
                setShowBadge(false)
            }
            val nm = getSystemService(NotificationManager::class.java)
            nm?.createNotificationChannel(channel)
        }
    }

    companion object {
        const val VPN_CHANNEL_ID = "glash_vpn_service"

        lateinit var instance: GlashApp
            private set
    }
}
