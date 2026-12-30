package dev.glash.android

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.RemoteException
import android.util.Log
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

/**
 * Lightweight Messenger IPC contract between the UI process (`dev.glash.android`)
 * and the dedicated `:vpn` process (`GlashVpnService`).
 */
object VpnIpc {
    const val ACTION_CONTROL = "dev.glash.android.ACTION_CONTROL"
    const val ACTION_KEEPALIVE = "dev.glash.android.action.KEEPALIVE"
    const val EXTRA_PREFS_BUNDLE = "extra_prefs_bundle"

    // Client type passed in MSG_REGISTER_CLIENT.arg1
    const val CLIENT_TYPE_UI = 1
    const val CLIENT_TYPE_TILE = 2

    // Client -> :vpn service
    const val MSG_REGISTER_CLIENT = 1
    const val MSG_UNREGISTER_CLIENT = 2
    const val MSG_ENSURE_DAEMON = 3
    const val MSG_RESTART_DAEMON = 4
    const val MSG_STOP_VPN = 5
    const val MSG_SYNC_PREFS = 6
    const val MSG_REFRESH_INFO = 7
    const val MSG_GET_LOGS = 8

    // :vpn service -> Client
    const val MSG_VPN_STATE = 101
    const val MSG_DAEMON_SNAPSHOT = 102
    const val MSG_DAEMON_BOOT_RESULT = 103
    const val MSG_LOGS_RESULT = 104

    // Bundle keys
    const val KEY_STATUS = "status"
    const val KEY_RX_BPS = "rx_bps"
    const val KEY_TX_BPS = "tx_bps"
    const val KEY_ERROR = "error"

    const val KEY_SUCCESS = "success"
    const val KEY_BOOT_URL = "boot_url"
    const val KEY_BOOT_NONCE = "boot_nonce"
    const val KEY_LISTEN_BASE_URL = "listen_base_url"
    const val KEY_LOGS = "logs"

    private const val KEY_DAEMON_RUNNING = "d_running"
    private const val KEY_VERSION = "d_version"
    private const val KEY_MIHOMO_RUNNING = "d_mihomo_running"
    private const val KEY_MIHOMO_VERSION = "d_mihomo_version"
    private const val KEY_MIHOMO_ERROR = "d_mihomo_error"
    private const val KEY_APP_MODE = "d_app_mode"
    private const val KEY_INITIALIZED = "d_initialized"
    private const val KEY_ACTIVE_PROFILE = "d_active_profile"
    private const val KEY_PROXY_MODE = "d_proxy_mode"
    private const val KEY_MIXED_PORT = "d_mixed_port"
    private const val KEY_SOCKS_PORT = "d_socks_port"
    private const val KEY_HTTP_PORT = "d_http_port"
    private const val KEY_DNS_LISTEN = "d_dns_listen"
    private const val KEY_TUN_ATTACHED = "d_tun_attached"
    private const val KEY_ACTIVE_TCP = "d_active_tcp"
    private const val KEY_ACTIVE_UDP = "d_active_udp"
    private const val KEY_TOTAL_DNS = "d_total_dns"
    private const val KEY_BYTES_TX = "d_bytes_tx"
    private const val KEY_BYTES_RX = "d_bytes_rx"
    private const val KEY_LAST_ERROR = "d_last_error"

    fun VpnRuntimeState.toBundle(): Bundle = Bundle().apply {
        putInt(KEY_STATUS, status.ordinal)
        putLong(KEY_RX_BPS, rxBytesPerSec)
        putLong(KEY_TX_BPS, txBytesPerSec)
        putString(KEY_ERROR, errorMessage)
    }

    fun vpnStateFromBundle(bundle: Bundle?): VpnRuntimeState {
        if (bundle == null) return VpnRuntimeState()
        val ord = bundle.getInt(KEY_STATUS, VpnStatus.STOPPED.ordinal)
        val status = VpnStatus.entries.getOrElse(ord) { VpnStatus.STOPPED }
        return VpnRuntimeState(
            status = status,
            rxBytesPerSec = bundle.getLong(KEY_RX_BPS, 0L),
            txBytesPerSec = bundle.getLong(KEY_TX_BPS, 0L),
            errorMessage = bundle.getString(KEY_ERROR, "").orEmpty(),
        )
    }

    fun DaemonSnapshot.toBundle(target: Bundle = Bundle()): Bundle = target.apply {
        putBoolean(KEY_DAEMON_RUNNING, daemonRunning)
        putString(KEY_VERSION, version)
        putBoolean(KEY_MIHOMO_RUNNING, mihomoRunning)
        putString(KEY_MIHOMO_VERSION, mihomoVersion)
        putString(KEY_MIHOMO_ERROR, mihomoError)
        putString(KEY_APP_MODE, appMode)
        putBoolean(KEY_INITIALIZED, initialized)
        putString(KEY_ACTIVE_PROFILE, activeProfile)
        putString(KEY_PROXY_MODE, proxyMode)
        putInt(KEY_MIXED_PORT, mixedPort)
        putInt(KEY_SOCKS_PORT, socksPort)
        putInt(KEY_HTTP_PORT, httpPort)
        putString(KEY_DNS_LISTEN, dnsListen)
        putBoolean(KEY_TUN_ATTACHED, tunAttached)
        putLong(KEY_ACTIVE_TCP, activeTcp)
        putLong(KEY_ACTIVE_UDP, activeUdp)
        putLong(KEY_TOTAL_DNS, totalDns)
        putLong(KEY_BYTES_TX, bytesTx)
        putLong(KEY_BYTES_RX, bytesRx)
        putString(KEY_LAST_ERROR, lastError)
    }

    fun daemonSnapshotFromBundle(bundle: Bundle?): DaemonSnapshot {
        if (bundle == null) return DaemonSnapshot()
        return DaemonSnapshot(
            daemonRunning = bundle.getBoolean(KEY_DAEMON_RUNNING, false),
            version = bundle.getString(KEY_VERSION, "").orEmpty(),
            mihomoRunning = bundle.getBoolean(KEY_MIHOMO_RUNNING, false),
            mihomoVersion = bundle.getString(KEY_MIHOMO_VERSION, "").orEmpty(),
            mihomoError = bundle.getString(KEY_MIHOMO_ERROR, "").orEmpty(),
            appMode = bundle.getString(KEY_APP_MODE, "").orEmpty(),
            initialized = bundle.getBoolean(KEY_INITIALIZED, false),
            activeProfile = bundle.getString(KEY_ACTIVE_PROFILE, "").orEmpty(),
            proxyMode = bundle.getString(KEY_PROXY_MODE, "rule").orEmpty(),
            mixedPort = bundle.getInt(KEY_MIXED_PORT, 0),
            socksPort = bundle.getInt(KEY_SOCKS_PORT, 0),
            httpPort = bundle.getInt(KEY_HTTP_PORT, 0),
            dnsListen = bundle.getString(KEY_DNS_LISTEN, GlashPrefs.DEFAULT_DNS_LISTEN).orEmpty(),
            tunAttached = bundle.getBoolean(KEY_TUN_ATTACHED, false),
            activeTcp = bundle.getLong(KEY_ACTIVE_TCP, 0L),
            activeUdp = bundle.getLong(KEY_ACTIVE_UDP, 0L),
            totalDns = bundle.getLong(KEY_TOTAL_DNS, 0L),
            bytesTx = bundle.getLong(KEY_BYTES_TX, 0L),
            bytesRx = bundle.getLong(KEY_BYTES_RX, 0L),
            lastError = bundle.getString(KEY_LAST_ERROR, "").orEmpty(),
        )
    }
}

/**
 * UI-process mirror of VPN & Daemon state pushed from `:vpn` via Messenger IPC.
 */
object VpnClientState {
    private val _vpnState = MutableStateFlow(VpnRuntimeState())
    val vpnState: StateFlow<VpnRuntimeState> = _vpnState.asStateFlow()

    private val _daemonSnapshot = MutableStateFlow(DaemonSnapshot())
    val daemonSnapshot: StateFlow<DaemonSnapshot> = _daemonSnapshot.asStateFlow()

    @Volatile
    var listenBaseUrl: String = "http://${GlashPrefs.DEFAULT_LISTEN_ADDR}"
        private set

    fun updateVpnState(state: VpnRuntimeState) {
        _vpnState.value = state
    }

    fun updateDaemonSnapshot(snapshot: DaemonSnapshot) {
        _daemonSnapshot.value = snapshot
    }

    fun updateListenBaseUrl(url: String) {
        if (url.isNotEmpty()) listenBaseUrl = url
    }
}

data class DaemonBootReply(
    val success: Boolean,
    val bootUrl: String,
    val bootNonce: String,
    val listenBaseUrl: String,
    val error: String,
    val snapshot: DaemonSnapshot,
)

/**
 * Messenger IPC client used by MainActivity (UI process) to coordinate with GlashVpnService (:vpn).
 */
class VpnServiceClient(
    context: Context,
    private val onConnected: () -> Unit = {},
    private val onDisconnected: () -> Unit = {},
) {
    private val appContext = context.applicationContext
    private val reqSeq = AtomicInteger(1)
    private val bootCallbacks = ConcurrentHashMap<Int, (DaemonBootReply) -> Unit>()
    private val logCallbacks = ConcurrentHashMap<Int, (String) -> Unit>()

    private var serviceMessenger: Messenger? = null
    private var isBound = false
    private var pendingPrefsSync: Pair<Bundle, Boolean>? = null

    private val incomingHandler = Handler(Looper.getMainLooper()) { msg ->
        when (msg.what) {
            VpnIpc.MSG_VPN_STATE -> {
                VpnClientState.updateVpnState(VpnIpc.vpnStateFromBundle(msg.data))
                true
            }
            VpnIpc.MSG_DAEMON_SNAPSHOT -> {
                VpnClientState.updateDaemonSnapshot(VpnIpc.daemonSnapshotFromBundle(msg.data))
                true
            }
            VpnIpc.MSG_DAEMON_BOOT_RESULT -> {
                val data = msg.data
                val snap = VpnIpc.daemonSnapshotFromBundle(data)
                val baseUrl = data.getString(VpnIpc.KEY_LISTEN_BASE_URL, VpnClientState.listenBaseUrl).orEmpty()
                VpnClientState.updateDaemonSnapshot(snap)
                VpnClientState.updateListenBaseUrl(baseUrl)
                val reply = DaemonBootReply(
                    success = data.getBoolean(VpnIpc.KEY_SUCCESS, false),
                    bootUrl = data.getString(VpnIpc.KEY_BOOT_URL, "").orEmpty(),
                    bootNonce = data.getString(VpnIpc.KEY_BOOT_NONCE, "").orEmpty(),
                    listenBaseUrl = baseUrl,
                    error = data.getString(VpnIpc.KEY_ERROR, "").orEmpty(),
                    snapshot = snap,
                )
                bootCallbacks.remove(msg.arg1)?.invoke(reply)
                true
            }
            VpnIpc.MSG_LOGS_RESULT -> {
                val logs = msg.data.getString(VpnIpc.KEY_LOGS, "(暂无日志)").orEmpty()
                logCallbacks.remove(msg.arg1)?.invoke(logs)
                true
            }
            else -> false
        }
    }

    private val clientMessenger = Messenger(incomingHandler)

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, binder: IBinder?) {
            val remote = binder?.let { Messenger(it) } ?: return
            serviceMessenger = remote
            sendRaw(Message.obtain(null, VpnIpc.MSG_REGISTER_CLIENT, VpnIpc.CLIENT_TYPE_UI, 0).apply {
                replyTo = clientMessenger
            })
            // Sync UI prefs immediately on connect so :vpn always has fresh settings.
            val pending = pendingPrefsSync
            pendingPrefsSync = null
            if (pending != null) {
                sendSyncPrefs(pending.first, pending.second)
            } else {
                sendSyncPrefs(GlashApp.instance.prefs.toBundle(), reloadIfRunning = false)
            }
            onConnected()
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            serviceMessenger = null
            failPendingCallbacks("VPN 控制进程已断开")
            onDisconnected()
        }
    }

    val isConnected: Boolean
        get() = serviceMessenger != null

    fun bind() {
        if (isBound) return
        val intent = Intent(appContext, GlashVpnService::class.java).setAction(VpnIpc.ACTION_CONTROL)
        isBound = runCatching {
            appContext.bindService(intent, connection, Context.BIND_AUTO_CREATE)
        }.getOrDefault(false)
    }

    fun unbind() {
        if (!isBound) return
        if (serviceMessenger != null) {
            sendRaw(Message.obtain(null, VpnIpc.MSG_UNREGISTER_CLIENT).apply {
                replyTo = clientMessenger
            })
        }
        serviceMessenger = null
        isBound = false
        runCatching { appContext.unbindService(connection) }
        bootCallbacks.clear()
        logCallbacks.clear()
        incomingHandler.removeCallbacksAndMessages(null)
    }

    fun ensureDaemon(restart: Boolean, callback: (DaemonBootReply) -> Unit) {
        val id = reqSeq.getAndIncrement()
        bootCallbacks[id] = callback
        val what = if (restart) VpnIpc.MSG_RESTART_DAEMON else VpnIpc.MSG_ENSURE_DAEMON
        val ok = sendRaw(Message.obtain(null, what, id, 0).apply {
            replyTo = clientMessenger
        })
        if (!ok) {
            bootCallbacks.remove(id)?.invoke(
                DaemonBootReply(
                    success = false,
                    bootUrl = "",
                    bootNonce = "",
                    listenBaseUrl = VpnClientState.listenBaseUrl,
                    error = "无法连接到本地 VPN 控制进程",
                    snapshot = VpnClientState.daemonSnapshot.value,
                ),
            )
        }
    }

    fun stopVpn() {
        if (!sendRaw(Message.obtain(null, VpnIpc.MSG_STOP_VPN))) {
            GlashVpnService.stop(appContext)
        }
    }

    fun syncPrefs(prefs: GlashPrefs, reloadIfRunning: Boolean) {
        val bundle = prefs.toBundle()
        if (!sendSyncPrefs(bundle, reloadIfRunning)) {
            pendingPrefsSync = bundle to reloadIfRunning
            if (reloadIfRunning) {
                GlashVpnService.reloadIfRunning(appContext, bundle)
            }
        }
    }

    fun refreshInfo() {
        sendRaw(Message.obtain(null, VpnIpc.MSG_REFRESH_INFO).apply {
            replyTo = clientMessenger
        })
    }

    fun requestLogs(callback: (String) -> Unit) {
        val id = reqSeq.getAndIncrement()
        logCallbacks[id] = callback
        val ok = sendRaw(Message.obtain(null, VpnIpc.MSG_GET_LOGS, id, 0).apply {
            replyTo = clientMessenger
        })
        if (!ok) {
            logCallbacks.remove(id)?.invoke("(无法连接到 VPN 控制进程)")
        }
    }

    private fun sendSyncPrefs(bundle: Bundle, reloadIfRunning: Boolean): Boolean {
        return sendRaw(
            Message.obtain(null, VpnIpc.MSG_SYNC_PREFS, if (reloadIfRunning) 1 else 0, 0).apply {
                data = bundle
            },
        )
    }

    private fun sendRaw(msg: Message): Boolean {
        val remote = serviceMessenger ?: return false
        return try {
            remote.send(msg)
            true
        } catch (e: RemoteException) {
            Log.w(TAG, "IPC send failed: ${e.message}")
            serviceMessenger = null
            false
        }
    }

    private fun failPendingCallbacks(reason: String) {
        val snap = VpnClientState.daemonSnapshot.value
        val boots = bootCallbacks.values.toList()
        bootCallbacks.clear()
        for (cb in boots) {
            cb(DaemonBootReply(false, "", "", VpnClientState.listenBaseUrl, reason, snap))
        }
        val logs = logCallbacks.values.toList()
        logCallbacks.clear()
        for (cb in logs) {
            cb("($reason)")
        }
    }

    companion object {
        private const val TAG = "VpnServiceClient"
    }
}
