package dev.glash.android

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.Locale

/**
 * Caches VPN PendingIntents and NotificationCompat.Builder, and deduplicates
 * NotificationManager.notify() calls to prevent redundant SystemUI Binder wakeups.
 */
internal class VpnNotificationHelper(private val serviceContext: Context) {

    @Volatile
    private var lastNotifText: String? = null

    val openMainPendingIntent: PendingIntent by lazy {
        PendingIntent.getActivity(
            serviceContext,
            1,
            Intent(serviceContext, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private val stopVpnPendingIntent: PendingIntent by lazy {
        PendingIntent.getService(
            serviceContext,
            2,
            Intent(serviceContext, GlashVpnService::class.java).setAction(GlashVpnService.ACTION_STOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private val builder: NotificationCompat.Builder by lazy {
        NotificationCompat.Builder(serviceContext, GlashApp.VPN_CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_vpn_tile)
            .setContentTitle("Glash VPN")
            .setContentIntent(openMainPendingIntent)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .addAction(0, serviceContext.getString(R.string.vpn_disconnect_action), stopVpnPendingIntent)
    }

    fun buildForForeground(subText: String): Notification {
        lastNotifText = subText
        return builder.setContentText(subText).build()
    }

    fun updateIfChanged(contentText: String) {
        if (contentText == lastNotifText) return
        lastNotifText = contentText
        val nm = serviceContext.getSystemService(NotificationManager::class.java) ?: return
        nm.notify(NOTIF_ID, builder.setContentText(contentText).build())
    }

    fun reset() {
        lastNotifText = null
    }

    companion object {
        const val NOTIF_ID = 1001

        fun formatRate(bytesPerSec: Long): String = when {
            bytesPerSec >= 1024L * 1024L -> String.format(Locale.US, "%.1f MB/s", bytesPerSec / (1024.0 * 1024.0))
            bytesPerSec >= 1024L -> String.format(Locale.US, "%.0f KB/s", bytesPerSec / 1024.0)
            else -> "${bytesPerSec} B/s"
        }
    }
}

/**
 * Screen-aware VPN traffic monitor: tracks `ACTION_SCREEN_ON/OFF` + `PowerManager.isInteractive`,
 * forwards `SCREEN_STATE <0|1>` to `libglashd.so`, suspends completely when screen is off (0 wakeups),
 * and polls Unix socket `STATUS` every 3s while interactive.
 */
internal class VpnTrafficMonitor(
    private val serviceContext: Context,
    private val scope: CoroutineScope,
    private val notifHelper: VpnNotificationHelper,
    private val isVpnRunning: () -> Boolean,
    private val onTrafficTick: (rxRate: Long, txRate: Long) -> Unit,
    private val onSnapshotRefreshed: (DaemonSnapshot) -> Unit,
) {
    @Volatile private var job: Job? = null
    @Volatile private var isScreenOn = true
    private var receiverRegistered = false

    private val screenReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            when (intent?.action) {
                Intent.ACTION_SCREEN_OFF -> {
                    isScreenOn = false
                    stop()
                    scope.launch { GlashApp.instance.daemon.sendScreenState(interactive = false) }
                }
                Intent.ACTION_SCREEN_ON -> {
                    isScreenOn = true
                    scope.launch { GlashApp.instance.daemon.sendScreenState(interactive = true) }
                    if (isVpnRunning()) start()
                }
            }
        }
    }

    fun register() {
        isScreenOn = serviceContext.getSystemService(PowerManager::class.java)?.isInteractive != false
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_SCREEN_OFF)
        }
        runCatching {
            ContextCompat.registerReceiver(serviceContext, screenReceiver, filter, ContextCompat.RECEIVER_NOT_EXPORTED)
            receiverRegistered = true
        }.onFailure { Log.w(TAG, "Failed to register screen receiver", it) }
    }

    fun unregister() {
        stop()
        if (receiverRegistered) {
            receiverRegistered = false
            runCatching { serviceContext.unregisterReceiver(screenReceiver) }
        }
    }

    suspend fun syncScreenStateAndStartIfInteractive(daemon: DaemonController) {
        isScreenOn = serviceContext.getSystemService(PowerManager::class.java)?.isInteractive != false
        daemon.sendScreenState(isScreenOn)
        if (isScreenOn) start()
    }

    fun start() {
        if (!isScreenOn || !isVpnRunning()) return
        job?.cancel()
        job = scope.launch {
            var prevRx = -1L
            var prevTx = -1L
            var prevTime = System.currentTimeMillis()
            var checkedBootstrapOnce = false
            val daemon = GlashApp.instance.daemon

            while (isActive && isScreenOn && isVpnRunning()) {
                val stats = daemon.queryTunStats()
                val now = System.currentTimeMillis()
                val elapsedMs = (now - prevTime).coerceAtLeast(1000L)
                if (stats != null) {
                    val rxRate = if (prevRx >= 0 && stats.bytesRx >= prevRx) {
                        (stats.bytesRx - prevRx) * 1000L / elapsedMs
                    } else 0L
                    val txRate = if (prevTx >= 0 && stats.bytesTx >= prevTx) {
                        (stats.bytesTx - prevTx) * 1000L / elapsedMs
                    } else 0L
                    prevRx = stats.bytesRx
                    prevTx = stats.bytesTx
                    prevTime = now

                    onTrafficTick(rxRate, txRate)

                    var snap = daemon.snapshot.value
                    if (!snap.mihomoRunning && !checkedBootstrapOnce && stats.bytesRx == 0L && stats.bytesTx == 0L) {
                        checkedBootstrapOnce = true
                        snap = daemon.refreshInfo()
                        onSnapshotRefreshed(snap)
                    }
                    val text = if (!snap.mihomoRunning && stats.bytesRx == 0L && stats.bytesTx == 0L) {
                        "VPN 已开启 · 内核待机（请在面板导入或启动配置）"
                    } else {
                        val modeLabel = snap.proxyMode.replaceFirstChar { it.uppercase(Locale.US) }
                        "↓ ${VpnNotificationHelper.formatRate(rxRate)} · ↑ ${VpnNotificationHelper.formatRate(txRate)} · $modeLabel"
                    }
                    notifHelper.updateIfChanged(text)
                }
                delay(MONITOR_INTERVAL_MS)
            }
        }
    }

    fun stop() {
        job?.cancel()
        job = null
    }

    companion object {
        private const val TAG = "VpnTrafficMonitor"
        private const val MONITOR_INTERVAL_MS = 3_000L
    }
}
