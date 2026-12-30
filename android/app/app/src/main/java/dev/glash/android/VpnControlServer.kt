package dev.glash.android

import android.os.Bundle
import android.os.DeadObjectException
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.RemoteException
import dev.glash.android.VpnIpc.toBundle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import java.util.concurrent.ConcurrentHashMap

/**
 * `:vpn`-side Messenger IPC server managing bound UI/Tile clients (`linkToDeath` tracking),
 * state/snapshot broadcasts, and control message dispatch for [GlashVpnService].
 */
internal class VpnControlServer(
    private val serviceScope: CoroutineScope,
    private val callbacks: Callbacks,
) {
    interface Callbacks {
        fun currentVpnState(): VpnRuntimeState
        fun onUiClientRegistered()
        fun onClientsChanged()
        fun onCancelIdleShutdown()
        fun onStopVpnRequested()
        fun onPrefsSynced(bundle: Bundle, reloadIfRunning: Boolean)
    }

    private data class BoundClient(
        val messenger: Messenger,
        val isUiClient: Boolean,
        val deathRecipient: IBinder.DeathRecipient,
    )

    private val mainHandler = Handler(Looper.getMainLooper())
    private val boundClients = ConcurrentHashMap<IBinder, BoundClient>()

    private val controlHandler = Handler(Looper.getMainLooper()) { msg ->
        handleControlMessage(msg)
        true
    }

    private val messenger = Messenger(controlHandler)
    val binder: IBinder get() = messenger.binder

    fun hasActiveUiClients(): Boolean = boundClients.values.any { it.isUiClient }

    fun clearAllClients() {
        val entries = boundClients.entries.toList()
        boundClients.clear()
        for ((binder, client) in entries) {
            runCatching { binder.unlinkToDeath(client.deathRecipient, 0) }
        }
    }

    fun destroy() {
        controlHandler.removeCallbacksAndMessages(null)
        mainHandler.removeCallbacksAndMessages(null)
        clearAllClients()
    }

    fun broadcastVpnState(state: VpnRuntimeState) {
        if (boundClients.isEmpty()) return
        val bundle = state.toBundle()
        for ((binder, client) in boundClients) {
            val msg = Message.obtain(null, VpnIpc.MSG_VPN_STATE).apply { data = Bundle(bundle) }
            if (!sendSafe(client.messenger, msg)) unregisterClientByBinder(binder)
        }
    }

    fun broadcastSnapshot(snapshot: DaemonSnapshot) {
        if (boundClients.isEmpty()) return
        val bundle = snapshot.toBundle()
        for ((binder, client) in boundClients) {
            val msg = Message.obtain(null, VpnIpc.MSG_DAEMON_SNAPSHOT).apply { data = Bundle(bundle) }
            if (!sendSafe(client.messenger, msg)) unregisterClientByBinder(binder)
        }
    }

    private fun handleControlMessage(msg: Message) {
        when (msg.what) {
            VpnIpc.MSG_REGISTER_CLIENT ->
                msg.replyTo?.let { registerClient(it, msg.arg1 == VpnIpc.CLIENT_TYPE_UI) }
            VpnIpc.MSG_UNREGISTER_CLIENT ->
                msg.replyTo?.binder?.let { unregisterClientByBinder(it) }
            VpnIpc.MSG_ENSURE_DAEMON, VpnIpc.MSG_RESTART_DAEMON -> {
                callbacks.onCancelIdleShutdown()
                val reply = msg.replyTo
                val reqId = msg.arg1
                val restart = msg.what == VpnIpc.MSG_RESTART_DAEMON
                serviceScope.launch {
                    val daemon = GlashApp.instance.daemon
                    val res = if (restart) daemon.restartDaemon() else daemon.ensureStarted()
                    sendBootReply(reply, reqId, res, daemon)
                    if (res.isSuccess) broadcastSnapshot(daemon.snapshot.value)
                }
            }
            VpnIpc.MSG_STOP_VPN -> callbacks.onStopVpnRequested()
            VpnIpc.MSG_SYNC_PREFS -> {
                val bundle = msg.data
                if (bundle != null && !bundle.isEmpty) {
                    callbacks.onPrefsSynced(bundle, reloadIfRunning = msg.arg1 != 0)
                }
            }
            VpnIpc.MSG_REFRESH_INFO -> {
                val reply = msg.replyTo
                serviceScope.launch {
                    val snap = GlashApp.instance.daemon.refreshInfo()
                    if (reply != null) sendSnapshotTo(reply, snap) else broadcastSnapshot(snap)
                }
            }
            VpnIpc.MSG_GET_LOGS -> {
                val reply = msg.replyTo ?: return
                val reqId = msg.arg1
                serviceScope.launch {
                    val logs = GlashApp.instance.daemon.getRecentLogs()
                    val response = Message.obtain(null, VpnIpc.MSG_LOGS_RESULT, reqId, 0).apply {
                        data = Bundle().apply { putString(VpnIpc.KEY_LOGS, logs) }
                    }
                    sendSafe(reply, response)
                }
            }
        }
    }

    private fun registerClient(clientMessenger: Messenger, isUiClient: Boolean) {
        val clientBinder = clientMessenger.binder
        boundClients.remove(clientBinder)?.let { runCatching { clientBinder.unlinkToDeath(it.deathRecipient, 0) } }
        val dr = IBinder.DeathRecipient { mainHandler.post { unregisterClientByBinder(clientBinder) } }
        runCatching { clientBinder.linkToDeath(dr, 0) }
        boundClients[clientBinder] = BoundClient(clientMessenger, isUiClient, dr)

        if (isUiClient) callbacks.onUiClientRegistered()
        sendVpnStateTo(clientMessenger, callbacks.currentVpnState())
        sendSnapshotTo(clientMessenger, GlashApp.instance.daemon.snapshot.value)
    }

    private fun unregisterClientByBinder(clientBinder: IBinder) {
        boundClients.remove(clientBinder)?.let { runCatching { clientBinder.unlinkToDeath(it.deathRecipient, 0) } }
        callbacks.onClientsChanged()
    }

    private fun sendBootReply(
        reply: Messenger?,
        reqId: Int,
        res: Result<DaemonSnapshot>,
        daemon: DaemonController,
    ) {
        if (reply == null) return
        val bundle = res.getOrElse { daemon.snapshot.value }.toBundle().apply {
            putBoolean(VpnIpc.KEY_SUCCESS, res.isSuccess)
            putString(VpnIpc.KEY_BOOT_URL, daemon.bootUrl)
            putString(VpnIpc.KEY_BOOT_NONCE, daemon.bootNonce)
            putString(VpnIpc.KEY_LISTEN_BASE_URL, daemon.listenBaseUrl)
            putString(VpnIpc.KEY_ERROR, res.exceptionOrNull()?.message.orEmpty())
        }
        sendSafe(reply, Message.obtain(null, VpnIpc.MSG_DAEMON_BOOT_RESULT, reqId, 0).apply { data = bundle })
    }

    private fun sendVpnStateTo(target: Messenger, state: VpnRuntimeState) {
        sendSafe(target, Message.obtain(null, VpnIpc.MSG_VPN_STATE).apply { data = state.toBundle() })
    }

    private fun sendSnapshotTo(target: Messenger, snapshot: DaemonSnapshot) {
        sendSafe(target, Message.obtain(null, VpnIpc.MSG_DAEMON_SNAPSHOT).apply { data = snapshot.toBundle() })
    }

    private fun sendSafe(target: Messenger, msg: Message): Boolean = try {
        target.send(msg)
        true
    } catch (_: DeadObjectException) {
        false
    } catch (_: RemoteException) {
        false
    }
}
