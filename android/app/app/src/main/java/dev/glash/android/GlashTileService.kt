package dev.glash.android

import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import androidx.core.service.quicksettings.PendingIntentActivityWrapper
import androidx.core.service.quicksettings.TileServiceCompat

class GlashTileService : TileService() {

    private var serviceMessenger: Messenger? = null
    private var isBound = false
    private var lastKnownState: VpnRuntimeState = VpnClientState.vpnState.value

    private val verifyNotRunningRunnable = Runnable {
        if (serviceMessenger == null && lastKnownState.status != VpnStatus.STOPPED) {
            val stopped = VpnRuntimeState(status = VpnStatus.STOPPED)
            lastKnownState = stopped
            VpnClientState.updateVpnState(stopped)
            syncTileState(stopped)
        }
    }

    private val incomingHandler = Handler(Looper.getMainLooper()) { msg ->
        if (msg.what == VpnIpc.MSG_VPN_STATE) {
            val state = VpnIpc.vpnStateFromBundle(msg.data)
            lastKnownState = state
            VpnClientState.updateVpnState(state)
            syncTileState(state)
            true
        } else {
            false
        }
    }

    private val clientMessenger = Messenger(incomingHandler)

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, binder: IBinder?) {
            val remote = binder?.let { Messenger(it) } ?: return
            incomingHandler.removeCallbacks(verifyNotRunningRunnable)
            serviceMessenger = remote
            runCatching {
                remote.send(Message.obtain(null, VpnIpc.MSG_REGISTER_CLIENT, VpnIpc.CLIENT_TYPE_TILE, 0).apply {
                    replyTo = clientMessenger
                })
            }
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            serviceMessenger = null
            val stopped = VpnRuntimeState(status = VpnStatus.STOPPED)
            lastKnownState = stopped
            VpnClientState.updateVpnState(stopped)
            syncTileState(stopped)
        }
    }

    override fun onStartListening() {
        super.onStartListening()
        lastKnownState = VpnClientState.vpnState.value
        syncTileState(lastKnownState)
        bindToRunningVpnService()
    }

    override fun onStopListening() {
        unbindVpnService()
        super.onStopListening()
    }

    override fun onDestroy() {
        unbindVpnService()
        super.onDestroy()
    }

    override fun onClick() {
        super.onClick()
        incomingHandler.removeCallbacks(verifyNotRunningRunnable)
        val current = lastKnownState.status
        if (current == VpnStatus.RUNNING || current == VpnStatus.STARTING) {
            val remote = serviceMessenger
            val sent = remote != null && runCatching {
                remote.send(Message.obtain(null, VpnIpc.MSG_STOP_VPN))
            }.isSuccess
            if (!sent) {
                GlashVpnService.stop(this)
            }
            val stopping = VpnRuntimeState(status = VpnStatus.STOPPED)
            lastKnownState = stopping
            syncTileState(stopping)
            return
        }

        val prepareIntent = VpnService.prepare(this)
        if (prepareIntent == null) {
            GlashVpnService.start(this)
            val starting = VpnRuntimeState(status = VpnStatus.STARTING)
            lastKnownState = starting
            syncTileState(starting)
        } else {
            // VPN permission hasn't been granted yet: open MainActivity to show the system VPN prompt.
            val launchIntent = Intent(this, MainActivity::class.java).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                putExtra(MainActivity.EXTRA_AUTO_START_VPN, true)
            }
            val wrapper = PendingIntentActivityWrapper(
                this,
                10,
                launchIntent,
                PendingIntent.FLAG_UPDATE_CURRENT,
                false,
            )
            TileServiceCompat.startActivityAndCollapse(this, wrapper)
        }
    }

    private fun bindToRunningVpnService() {
        if (isBound) return
        // Bind WITHOUT BIND_AUTO_CREATE so pulling down Quick Settings never spawns :vpn when VPN is OFF.
        val intent = Intent(this, GlashVpnService::class.java).setAction(VpnIpc.ACTION_CONTROL)
        isBound = runCatching { bindService(intent, connection, 0) }.getOrDefault(false)
        incomingHandler.removeCallbacks(verifyNotRunningRunnable)
        if (serviceMessenger == null) {
            incomingHandler.postDelayed(verifyNotRunningRunnable, 150L)
        }
    }

    private fun unbindVpnService() {
        incomingHandler.removeCallbacksAndMessages(null)
        if (!isBound) return
        serviceMessenger?.let { remote ->
            runCatching {
                remote.send(Message.obtain(null, VpnIpc.MSG_UNREGISTER_CLIENT).apply {
                    replyTo = clientMessenger
                })
            }
        }
        serviceMessenger = null
        isBound = false
        runCatching { unbindService(connection) }
    }

    private fun syncTileState(state: VpnRuntimeState) {
        val tile = qsTile ?: return
        tile.label = getString(R.string.app_name)
        when (state.status) {
            VpnStatus.RUNNING -> {
                tile.state = Tile.STATE_ACTIVE
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    tile.subtitle = getString(R.string.vpn_connected)
                }
            }
            VpnStatus.STARTING -> {
                tile.state = Tile.STATE_ACTIVE
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    tile.subtitle = "连接中…"
                }
            }
            else -> {
                tile.state = Tile.STATE_INACTIVE
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    tile.subtitle = getString(R.string.vpn_disconnected)
                }
            }
        }
        tile.updateTile()
    }

    companion object {
        fun requestUpdate(context: Context) {
            runCatching {
                requestListeningState(
                    context,
                    ComponentName(context, GlashTileService::class.java),
                )
            }
        }
    }
}
