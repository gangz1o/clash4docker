package dev.glash.android

import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.IBinder
import android.os.ParcelFileDescriptor
import android.util.Log
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong

enum class VpnStatus { STOPPED, STARTING, RUNNING, ERROR }

data class VpnRuntimeState(
    val status: VpnStatus = VpnStatus.STOPPED,
    val rxBytesPerSec: Long = 0,
    val txBytesPerSec: Long = 0,
    val errorMessage: String = "",
)

class GlashVpnService : VpnService(), VpnControlServer.Callbacks {
    private sealed interface VpnCommand {
        data class Start(val seq: Long) : VpnCommand
        data class Reload(val seq: Long) : VpnCommand
        data class Stop(val seq: Long) : VpnCommand
        data object IdleShutdown : VpnCommand
    }

    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val commandChannel = Channel<VpnCommand>(Channel.UNLIMITED)
    private val networkUpdateChannel = Channel<UnderlyingNetworkInfo>(Channel.CONFLATED)
    private val commandSeq = AtomicLong(0L)

    private lateinit var notifHelper: VpnNotificationHelper
    private lateinit var prefsStore: VpnPrefsStore
    private lateinit var controlServer: VpnControlServer
    private lateinit var trafficMonitor: VpnTrafficMonitor
    private lateinit var networkTracker: UnderlyingNetworkTracker

    @Volatile private var desiredRunning = false
    @Volatile private var vpnInterface: ParcelFileDescriptor? = null
    @Volatile private var idleShutdownJob: Job? = null

    override fun onCreate() {
        super.onCreate()
        notifHelper = VpnNotificationHelper(this)
        prefsStore = VpnPrefsStore(applicationContext)
        controlServer = VpnControlServer(serviceScope, callbacks = this)
        trafficMonitor = VpnTrafficMonitor(
            serviceContext = this,
            scope = serviceScope,
            notifHelper = notifHelper,
            isVpnRunning = { desiredRunning && _vpnState.value.status == VpnStatus.RUNNING },
            onTrafficTick = { rx, tx -> updateVpnState(VpnRuntimeState(VpnStatus.RUNNING, rx, tx)) },
            onSnapshotRefreshed = { snap -> controlServer.broadcastSnapshot(snap) },
        )
        trafficMonitor.register()
        networkTracker = UnderlyingNetworkTracker(this) { info ->
            networkUpdateChannel.trySend(info)
        }

        // Single-consumer conflated loop serializes underlying network binding & SYSTEM_DNS IPC
        // off ConnectivityThread so rapid Wi-Fi/cellular handovers never race out of order.
        serviceScope.launch {
            for (info in networkUpdateChannel) {
                if (!desiredRunning || vpnInterface == null) continue
                runCatching {
                    setUnderlyingNetworks(info.network?.let { arrayOf(it) })
                }.onFailure { Log.w(TAG, "setUnderlyingNetworks failed", it) }
                GlashApp.instance.daemon.syncSystemDns(info.dnsServers, info.privateDnsHost)
            }
        }

        // Single-consumer FIFO command loop eliminates Start/Stop ordering races.
        serviceScope.launch {
            for (cmd in commandChannel) {
                when (cmd) {
                    is VpnCommand.Start -> executeStart(cmd.seq)
                    is VpnCommand.Reload -> executeReload(cmd.seq)
                    is VpnCommand.Stop -> executeStop()
                    VpnCommand.IdleShutdown -> executeIdleShutdown()
                }
            }
        }
    }

    override fun onBind(intent: Intent?): IBinder? {
        if (intent?.action == SERVICE_INTERFACE) return super.onBind(intent)
        if (intent?.action == VpnIpc.ACTION_CONTROL) return controlServer.binder
        return super.onBind(intent)
    }

    override fun onUnbind(intent: Intent?): Boolean {
        if (intent?.action == VpnIpc.ACTION_CONTROL) {
            controlServer.clearAllClients()
            maybeScheduleIdleShutdown()
        }
        return false
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        intent?.getBundleExtra(VpnIpc.EXTRA_PREFS_BUNDLE)?.let { prefsStore.updateFromBundle(it) }
        return when (intent?.action) {
            VpnIpc.ACTION_KEEPALIVE -> START_NOT_STICKY
            ACTION_STOP -> {
                enqueueStop()
                START_NOT_STICKY
            }
            ACTION_RELOAD_VPN -> {
                cancelIdleShutdown()
                if (!promoteForeground("正在应用 VPN 设置…")) return START_NOT_STICKY
                desiredRunning = true
                commandChannel.trySend(VpnCommand.Reload(commandSeq.incrementAndGet()))
                START_STICKY
            }
            else -> {
                cancelIdleShutdown()
                if (!promoteForeground(getString(R.string.vpn_starting))) return START_NOT_STICKY
                desiredRunning = true
                commandChannel.trySend(VpnCommand.Start(commandSeq.incrementAndGet()))
                START_STICKY
            }
        }
    }

    override fun currentVpnState(): VpnRuntimeState = _vpnState.value

    override fun onUiClientRegistered() {
        cancelIdleShutdown()
        val st = _vpnState.value.status
        if (!desiredRunning && st != VpnStatus.RUNNING && st != VpnStatus.STARTING) {
            runCatching { startService(Intent(this, GlashVpnService::class.java).setAction(VpnIpc.ACTION_KEEPALIVE)) }
        }
    }

    override fun onClientsChanged() = maybeScheduleIdleShutdown()
    override fun onCancelIdleShutdown() = cancelIdleShutdown()
    override fun onStopVpnRequested() = enqueueStop()

    override fun onPrefsSynced(bundle: Bundle, reloadIfRunning: Boolean) {
        prefsStore.updateFromBundle(bundle)
        val st = _vpnState.value.status
        if (reloadIfRunning && desiredRunning && (st == VpnStatus.RUNNING || st == VpnStatus.STARTING)) {
            cancelIdleShutdown()
            commandChannel.trySend(VpnCommand.Reload(commandSeq.incrementAndGet()))
        }
    }

    private fun enqueueStop() {
        desiredRunning = false
        commandChannel.trySend(VpnCommand.Stop(commandSeq.incrementAndGet()))
    }

    private fun cancelIdleShutdown() {
        idleShutdownJob?.cancel()
        idleShutdownJob = null
    }

    private fun maybeScheduleIdleShutdown() {
        val st = _vpnState.value.status
        if (desiredRunning || st == VpnStatus.RUNNING || st == VpnStatus.STARTING || controlServer.hasActiveUiClients()) {
            cancelIdleShutdown()
            return
        }
        if (idleShutdownJob?.isActive == true) return
        idleShutdownJob = serviceScope.launch {
            delay(IDLE_SHUTDOWN_GRACE_MS)
            commandChannel.trySend(VpnCommand.IdleShutdown)
        }
    }

    private suspend fun executeIdleShutdown() {
        val st = _vpnState.value.status
        if (desiredRunning || st == VpnStatus.RUNNING || st == VpnStatus.STARTING || controlServer.hasActiveUiClients()) return
        Log.i(TAG, "Idle grace (${IDLE_SHUTDOWN_GRACE_MS}ms) elapsed with VPN stopped & 0 UI clients; stopping daemon")
        GlashApp.instance.daemon.stopDaemon()
        controlServer.broadcastSnapshot(GlashApp.instance.daemon.snapshot.value)
        stopSelf()
    }

    private fun promoteForeground(subText: String): Boolean {
        val notification = notifHelper.buildForForeground(subText)
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                startForeground(VpnNotificationHelper.NOTIF_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
            } else {
                startForeground(VpnNotificationHelper.NOTIF_ID, notification)
            }
            true
        } catch (t: RuntimeException) {
            if (t !is SecurityException && t !is IllegalStateException) throw t
            Log.e(TAG, "startForeground failed", t)
            desiredRunning = false
            notifHelper.reset()
            updateVpnState(VpnRuntimeState(VpnStatus.ERROR, errorMessage = "前台服务启动失败: ${t.message}"), forceTileUpdate = true)
            maybeScheduleIdleShutdown()
            if (!controlServer.hasActiveUiClients()) stopSelf()
            false
        }
    }

    private suspend fun executeReload(seq: Long) {
        if (!desiredRunning || commandSeq.get() != seq) return
        val st = _vpnState.value.status
        if (st == VpnStatus.RUNNING || st == VpnStatus.STARTING) {
            executeStart(seq)
        } else {
            desiredRunning = false
            stopForeground(STOP_FOREGROUND_REMOVE)
            notifHelper.reset()
            maybeScheduleIdleShutdown()
        }
    }

    private suspend fun executeStart(seq: Long) {
        if (!desiredRunning || commandSeq.get() != seq) return
        cancelIdleShutdown()
        updateVpnState(VpnRuntimeState(status = VpnStatus.STARTING), forceTileUpdate = true)

        val lockdownActive = Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q &&
            runCatching { isLockdownEnabled }.getOrDefault(false)
        if (lockdownActive) {
            failVpn("检测到系统开启了「阻止未使用 VPN 的连接」，会拦截内置内核出站。请前往系统设置 → VPN → Glash 关闭该选项后重试")
            return
        }

        val daemon = GlashApp.instance.daemon
        val daemonResult = daemon.ensureStarted()
        if (!desiredRunning || commandSeq.get() != seq) return
        if (daemonResult.isFailure) {
            failVpn(daemonResult.exceptionOrNull()?.message ?: "控制面启动失败")
            return
        }
        controlServer.broadcastSnapshot(daemon.snapshot.value)

        tearDownCurrentTun(daemon)
        if (!desiredRunning || commandSeq.get() != seq) return

        val underlying = AndroidNetworkCompat.inspectUnderlyingNetwork(this)
        val prefs = prefsStore.get()
        val pfd = try {
            val builder = VpnTunnelBuilder.configure(Builder(), packageName, prefs, notifHelper.openMainPendingIntent)
            builder.establish()
        } catch (t: Throwable) {
            failVpn("建立系统 VPN 隧道失败: ${t.message}")
            return
        } ?: run {
            failVpn("未获得系统 VPN 授权，请重新点击开启 VPN")
            return
        }

        if (!desiredRunning || commandSeq.get() != seq) {
            runCatching { pfd.close() }
            return
        }
        vpnInterface = pfd
        runCatching {
            setUnderlyingNetworks(underlying.network?.let { arrayOf(it) })
        }.onFailure { Log.w(TAG, "Initial setUnderlyingNetworks failed", it) }
        daemon.syncSystemDns(underlying.dnsServers, underlying.privateDnsHost)
        networkTracker.start(initial = underlying)

        val attachResult = daemon.attachTun(pfd.fileDescriptor, prefs.mtu, prefs.enableIPv6, GlashPrefs.DEFAULT_DNS_LISTEN)
        if (!desiredRunning || commandSeq.get() != seq) {
            tearDownCurrentTun(daemon)
            return
        }
        if (attachResult.isFailure) {
            tearDownCurrentTun(daemon)
            failVpn(attachResult.exceptionOrNull()?.message ?: "挂载 TUN 协议栈失败")
            return
        }

        controlServer.broadcastSnapshot(daemon.snapshot.value)
        updateVpnState(VpnRuntimeState(status = VpnStatus.RUNNING), forceTileUpdate = true)
        notifHelper.updateIfChanged("已连接 · 等待流量")
        trafficMonitor.syncScreenStateAndStartIfInteractive(daemon)
    }

    private suspend fun executeStop() {
        val daemon = GlashApp.instance.daemon
        tearDownCurrentTun(daemon)
        if (desiredRunning) return
        notifHelper.reset()
        updateVpnState(VpnRuntimeState(status = VpnStatus.STOPPED), forceTileUpdate = true)
        controlServer.broadcastSnapshot(daemon.snapshot.value)
        stopForeground(STOP_FOREGROUND_REMOVE)
        maybeScheduleIdleShutdown()
    }

    private suspend fun tearDownCurrentTun(daemon: DaemonController) {
        if (::networkTracker.isInitialized) networkTracker.stop()
        trafficMonitor.stop()
        runCatching { daemon.detachTun() }
        val oldPfd = vpnInterface
        vpnInterface = null
        runCatching { oldPfd?.close() }
    }

    private fun failVpn(message: String) {
        Log.e(TAG, message)
        desiredRunning = false
        notifHelper.reset()
        updateVpnState(VpnRuntimeState(status = VpnStatus.ERROR, errorMessage = message), forceTileUpdate = true)
        stopForeground(STOP_FOREGROUND_REMOVE)
        maybeScheduleIdleShutdown()
    }

    private fun updateVpnState(newState: VpnRuntimeState, forceTileUpdate: Boolean = false) {
        val prev = _vpnState.value
        val statusChanged = prev.status != newState.status
        if (prev == newState && !forceTileUpdate) return
        _vpnState.value = newState
        controlServer.broadcastVpnState(newState)
        if (statusChanged || forceTileUpdate) GlashTileService.requestUpdate(this)
    }

    override fun onRevoke() {
        enqueueStop()
        super.onRevoke()
    }

    override fun onDestroy() {
        desiredRunning = false
        commandChannel.close()
        networkUpdateChannel.close()
        if (::networkTracker.isInitialized) networkTracker.stop()
        if (::trafficMonitor.isInitialized) trafficMonitor.unregister()
        if (::controlServer.isInitialized) controlServer.destroy()
        cancelIdleShutdown()

        val pfd = vpnInterface
        vpnInterface = null
        val daemon = GlashApp.instance.daemon
        if (pfd != null || daemon.snapshot.value.tunAttached) {
            val latch = CountDownLatch(1)
            Thread({
                try { daemon.detachTunBlocking(DETACH_DESTROY_TIMEOUT_MS) } finally { latch.countDown() }
            }, "glash-tun-detach").start()
            runCatching { latch.await(DETACH_DESTROY_TIMEOUT_MS.toLong(), TimeUnit.MILLISECONDS) }
        }
        runCatching { pfd?.close() }
        if (daemon.isDaemonRunning()) daemon.stopDaemonNonCancellableAsync()

        if (::notifHelper.isInitialized) notifHelper.reset()
        if (::prefsStore.isInitialized) prefsStore.shutdown()
        if (_vpnState.value.status == VpnStatus.RUNNING || _vpnState.value.status == VpnStatus.STARTING) {
            _vpnState.value = VpnRuntimeState(status = VpnStatus.STOPPED)
            GlashTileService.requestUpdate(this)
        }
        serviceScope.cancel()
        super.onDestroy()
    }

    companion object {
        private const val TAG = "GlashVpnService"
        private const val IDLE_SHUTDOWN_GRACE_MS = 60_000L
        private const val DETACH_DESTROY_TIMEOUT_MS = 1_000

        const val ACTION_START = "dev.glash.android.action.START_VPN"
        const val ACTION_STOP = "dev.glash.android.action.STOP_VPN"
        const val ACTION_RELOAD_VPN = "dev.glash.android.action.RELOAD_VPN"

        private val _vpnState = MutableStateFlow(VpnRuntimeState())
        val vpnState: StateFlow<VpnRuntimeState> = _vpnState.asStateFlow()

        fun start(context: Context) {
            val intent = Intent(context, GlashVpnService::class.java).setAction(ACTION_START)
            if (!GlashApp.instance.isVpnProcess) {
                intent.putExtra(VpnIpc.EXTRA_PREFS_BUNDLE, GlashApp.instance.prefs.toBundle())
            }
            runCatching { ContextCompat.startForegroundService(context, intent) }
                .onFailure { Log.e(TAG, "Failed to start GlashVpnService", it) }
        }

        fun stop(context: Context) {
            runCatching { context.startService(Intent(context, GlashVpnService::class.java).setAction(ACTION_STOP)) }
        }

        fun reloadIfRunning(context: Context, prefsBundle: Bundle? = null) {
            val isRunning = if (GlashApp.instance.isVpnProcess) {
                _vpnState.value.status == VpnStatus.RUNNING
            } else {
                VpnClientState.vpnState.value.status == VpnStatus.RUNNING
            }
            if (!isRunning) return
            val intent = Intent(context, GlashVpnService::class.java).setAction(ACTION_RELOAD_VPN)
            val bundle = prefsBundle ?: if (!GlashApp.instance.isVpnProcess) GlashApp.instance.prefs.toBundle() else null
            if (bundle != null) intent.putExtra(VpnIpc.EXTRA_PREFS_BUNDLE, bundle)
            runCatching { ContextCompat.startForegroundService(context, intent) }
                .onFailure { Log.w(TAG, "Failed to reload GlashVpnService", it) }
        }

        fun formatRate(bytesPerSec: Long): String = VpnNotificationHelper.formatRate(bytesPerSec)
    }
}
