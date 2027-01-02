package dev.glash.android

import android.app.PendingIntent
import android.content.Context
import android.net.IpPrefix
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.InetAddress
import java.util.concurrent.Executors

internal data class VpnPrefsSnapshot(
    val splitMode: String = GlashPrefs.SPLIT_MODE_BYPASS,
    val selectedPackages: Set<String> = emptySet(),
    val enableIPv6: Boolean = false,
    val bypassLan: Boolean = true,
    val mtu: Int = GlashPrefs.DEFAULT_MTU,
)

/**
 * `:vpn`-process-exclusive preference store backed by atomic `vpn_prefs_snapshot.json`
 * (tmp + rename). Never writes to UI's `glash_android_prefs.xml`, eliminating cross-process
 * SharedPreferences corruption.
 */
internal class VpnPrefsStore(private val appContext: Context) {

    private val snapshotFile = File(appContext.filesDir, SNAPSHOT_FILE_NAME)
    private val persistExecutor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "glash-vpn-prefs").apply { isDaemon = true }
    }

    @Volatile
    private var current: VpnPrefsSnapshot = loadInitialSnapshot()

    fun get(): VpnPrefsSnapshot = current

    fun updateFromBundle(bundle: Bundle) {
        val prev = current
        val next = VpnPrefsSnapshot(
            splitMode = bundle.getString(GlashPrefs.KEY_SPLIT_MODE, prev.splitMode)
                ?: GlashPrefs.SPLIT_MODE_BYPASS,
            selectedPackages = bundle.getStringArrayList(GlashPrefs.KEY_SELECTED_PACKAGES)?.toSet()
                ?: prev.selectedPackages,
            enableIPv6 = if (bundle.containsKey(GlashPrefs.KEY_ENABLE_IPV6)) {
                bundle.getBoolean(GlashPrefs.KEY_ENABLE_IPV6)
            } else {
                prev.enableIPv6
            },
            bypassLan = if (bundle.containsKey(GlashPrefs.KEY_BYPASS_LAN)) {
                bundle.getBoolean(GlashPrefs.KEY_BYPASS_LAN)
            } else {
                prev.bypassLan
            },
            mtu = if (bundle.containsKey(GlashPrefs.KEY_MTU)) {
                bundle.getInt(GlashPrefs.KEY_MTU, prev.mtu).coerceIn(1280, 9000)
            } else {
                prev.mtu
            },
        )
        if (next == prev && snapshotFile.exists()) return
        current = next
        persistExecutor.execute { writeAtomic(next) }
    }

    fun shutdown() {
        persistExecutor.shutdown()
    }

    private fun loadInitialSnapshot(): VpnPrefsSnapshot {
        readFromDisk()?.let { return it }
        // One-time read-only fallback from SharedPreferences if :vpn snapshot file does not exist yet.
        val legacy = GlashPrefs(appContext)
        return VpnPrefsSnapshot(
            splitMode = legacy.splitMode,
            selectedPackages = legacy.selectedPackages,
            enableIPv6 = legacy.enableIPv6,
            bypassLan = legacy.bypassLan,
            mtu = legacy.mtu,
        )
    }

    private fun readFromDisk(): VpnPrefsSnapshot? {
        if (!snapshotFile.exists()) return null
        return runCatching {
            val obj = JSONObject(snapshotFile.readText(Charsets.UTF_8))
            val pkgsArr = obj.optJSONArray("selectedPackages")
            val pkgs = LinkedHashSet<String>()
            if (pkgsArr != null) {
                for (i in 0 until pkgsArr.length()) {
                    val pkg = pkgsArr.optString(i, "")
                    if (pkg.isNotEmpty()) pkgs.add(pkg)
                }
            }
            VpnPrefsSnapshot(
                splitMode = obj.optString("splitMode", GlashPrefs.SPLIT_MODE_BYPASS),
                selectedPackages = pkgs,
                enableIPv6 = obj.optBoolean("enableIPv6", false),
                bypassLan = obj.optBoolean("bypassLan", true),
                mtu = obj.optInt("mtu", GlashPrefs.DEFAULT_MTU).coerceIn(1280, 9000),
            )
        }.onFailure {
            Log.w(TAG, "Failed to parse $SNAPSHOT_FILE_NAME; falling back", it)
        }.getOrNull()
    }

    private fun writeAtomic(snap: VpnPrefsSnapshot) {
        runCatching {
            val obj = JSONObject().apply {
                put("splitMode", snap.splitMode)
                put("selectedPackages", JSONArray(snap.selectedPackages.toList()))
                put("enableIPv6", snap.enableIPv6)
                put("bypassLan", snap.bypassLan)
                put("mtu", snap.mtu)
            }
            val tmp = File(appContext.filesDir, "$SNAPSHOT_FILE_NAME.tmp")
            tmp.outputStream().use { out ->
                out.write(obj.toString().toByteArray(Charsets.UTF_8))
                out.fd.sync()
            }
            if (!tmp.renameTo(snapshotFile)) {
                snapshotFile.writeText(obj.toString(), Charsets.UTF_8)
                runCatching { tmp.delete() }
            }
        }.onFailure {
            Log.w(TAG, "Failed to persist $SNAPSHOT_FILE_NAME", it)
        }
    }

    companion object {
        private const val TAG = "VpnPrefsStore"
        private const val SNAPSHOT_FILE_NAME = "vpn_prefs_snapshot.json"
    }
}

/**
 * Configures [VpnService.Builder] addresses, routes, LAN bypass, and split-tunnel rules.
 */
internal object VpnTunnelBuilder {
    private const val TAG = "VpnTunnelBuilder"

    private val LAN_CIDRS = listOf(
        "10.0.0.0" to 8,
        "172.16.0.0" to 12,
        "192.168.0.0" to 16,
        "169.254.0.0" to 16,
        "224.0.0.0" to 4,
        "255.255.255.255" to 32,
    )

    fun configure(
        builder: VpnService.Builder,
        selfPackageName: String,
        prefs: VpnPrefsSnapshot,
        configureIntent: PendingIntent,
    ): VpnService.Builder {
        builder
            .setSession("Glash")
            .setMtu(prefs.mtu)
            // Use 198.19.0.1/30 (disjoint from both Mihomo Fake-IP 198.18.0.0/16 and RFC 1918 LAN).
            .addAddress("198.19.0.1", 30)
            .addRoute("0.0.0.0", 0)
            .addDnsServer("198.19.0.2")
            .setConfigureIntent(configureIntent)

        if (prefs.enableIPv6) {
            builder
                .addAddress("fdfe:dcba:9876::1", 126)
                .addRoute("::", 0)
                .addDnsServer("fdfe:dcba:9876::2")
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && prefs.bypassLan) {
            for ((host, prefix) in LAN_CIDRS) {
                runCatching {
                    builder.excludeRoute(IpPrefix(InetAddress.getByName(host), prefix))
                }
            }
        }

        applySplitTunnel(builder, selfPackageName, prefs)
        return builder
    }

    private fun applySplitTunnel(
        builder: VpnService.Builder,
        selfPackageName: String,
        prefs: VpnPrefsSnapshot,
    ) {
        // Always exclude Glash's own UID so libglashd.so and libmihomo.so bypass VPN (zero routing loop).
        val selected = prefs.selectedPackages
        if (prefs.splitMode == GlashPrefs.SPLIT_MODE_ONLY && selected.isNotEmpty()) {
            var added = 0
            for (pkg in selected) {
                if (pkg == selfPackageName) continue
                if (runCatching { builder.addAllowedApplication(pkg) }.isSuccess) {
                    added++
                }
            }
            if (added == 0) {
                Log.w(TAG, "SPLIT_MODE_ONLY had 0 installed targets; falling back to disallowing self")
                requireDisallowSelf(builder, selfPackageName)
            }
        } else {
            requireDisallowSelf(builder, selfPackageName)
            for (pkg in selected) {
                if (pkg == selfPackageName) continue
                runCatching { builder.addDisallowedApplication(pkg) }
            }
        }
    }

    private fun requireDisallowSelf(builder: VpnService.Builder, selfPackageName: String) {
        runCatching {
            builder.addDisallowedApplication(selfPackageName)
        }.onFailure { err ->
            Log.e(TAG, "Failed to exclude $selfPackageName from VPN tunnel", err)
            throw IllegalStateException("无法将 Glash 自身排除出 VPN 隧道，已中止以避免流量回环: ${err.message}", err)
        }
    }
}
