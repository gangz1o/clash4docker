package dev.glash.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.util.Base64
import android.util.Log
import java.io.File
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.security.KeyStore
import java.security.cert.X509Certificate

internal data class UnderlyingNetworkInfo(
    val network: Network? = null,
    val dnsServers: List<String> = emptyList(),
    val privateDnsHost: String = "",
)

/**
 * Android runtime networking & TLS trust helpers for embedded Go binaries (`libglashd.so` & `libmihomo.so`):
 *  - Resolves Android 14+ Conscrypt APEX CA root directory (`/apex/com.android.conscrypt/cacerts`)
 *    alongside legacy `/system/etc/security/cacerts`, with an automatic `AndroidCAStore` PEM fallback.
 *  - Inspects and observes the active physical (non-VPN) underlying network so `GlashVpnService`
 *    can keep `setUnderlyingNetworks` synced and feed real Wi-Fi/cellular DNS IPs to Mihomo.
 */
internal object AndroidNetworkCompat {
    private const val TAG = "AndroidNetworkCompat"
    private const val FALLBACK_PEM_NAME = "android-cacerts.pem"

    private val SYSTEM_CA_DIRS = listOf(
        "/apex/com.android.conscrypt/cacerts",
        "/system/etc/security/cacerts",
    )

    private val USER_CA_DIRS = listOf(
        "/data/misc/keychain/certs-added",
        "/data/misc/user/0/cacerts-added",
    )

    private fun isNonEmptyReadableDir(path: String): Boolean = runCatching {
        val dir = File(path)
        dir.isDirectory && dir.canRead() && (dir.list()?.isNotEmpty() == true)
    }.getOrDefault(false)

    fun resolveCertEnv(filesDir: File): Map<String, String> {
        val dirs = ArrayList<String>(3)
        // Pick only the primary system root store (Conscrypt APEX on Android 14+, legacy /system on <=13)
        // so Go's crypto/x509 does not double-parse ~140 identical root certs under tight GOMEMLIMIT.
        SYSTEM_CA_DIRS.firstOrNull(::isNonEmptyReadableDir)?.let { dirs.add(it) }
        for (userDir in USER_CA_DIRS) {
            if (isNonEmptyReadableDir(userDir)) dirs.add(userDir)
        }
        if (dirs.isNotEmpty()) {
            return mapOf("SSL_CERT_DIR" to dirs.joinToString(":"))
        }

        // Extreme OEM/SELinux fallback: export AndroidCAStore trusted roots into app-private PEM bundle.
        val pemFile = exportAndroidCAStoreBundle(filesDir)
        if (pemFile != null) {
            return mapOf("SSL_CERT_FILE" to pemFile.absolutePath)
        }
        return emptyMap()
    }

    private fun exportAndroidCAStoreBundle(filesDir: File): File? = runCatching {
        val ks = KeyStore.getInstance("AndroidCAStore")
        ks.load(null, null)
        val sb = StringBuilder(128 * 1024)
        var count = 0
        val aliases = ks.aliases()
        while (aliases.hasMoreElements()) {
            val alias = aliases.nextElement()
            val cert = ks.getCertificate(alias) as? X509Certificate ?: continue
            sb.append("-----BEGIN CERTIFICATE-----\n")
            sb.append(Base64.encodeToString(cert.encoded, Base64.DEFAULT).trimEnd())
            sb.append("\n-----END CERTIFICATE-----\n")
            count++
        }
        if (count == 0) return@runCatching null
        filesDir.mkdirs()
        val target = File(filesDir, FALLBACK_PEM_NAME)
        val tmp = File(filesDir, ".$FALLBACK_PEM_NAME.tmp")
        tmp.writeText(sb.toString(), Charsets.UTF_8)
        if (!tmp.renameTo(target)) {
            target.writeText(sb.toString(), Charsets.UTF_8)
            runCatching { tmp.delete() }
        }
        Log.i(TAG, "Exported $count AndroidCAStore certificates to ${target.absolutePath}")
        target
    }.onFailure {
        Log.w(TAG, "Failed to export AndroidCAStore fallback bundle", it)
    }.getOrNull()

    fun inspectUnderlyingNetwork(context: Context): UnderlyingNetworkInfo {
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return UnderlyingNetworkInfo()
        return runCatching {
            val candidates = LinkedHashMap<Network, NetworkCapabilities>()
            val active = cm.activeNetwork
            if (active != null) {
                cm.getNetworkCapabilities(active)?.let { caps ->
                    if (isPhysicalInternetNetwork(caps)) candidates[active] = caps
                }
            }
            @Suppress("DEPRECATION")
            for (net in cm.allNetworks) {
                if (candidates.containsKey(net)) continue
                val caps = cm.getNetworkCapabilities(net) ?: continue
                if (isPhysicalInternetNetwork(caps)) candidates[net] = caps
            }
            val best = pickBestNetwork(candidates) ?: return@runCatching UnderlyingNetworkInfo()
            buildNetworkInfo(cm, best)
        }.onFailure {
            Log.w(TAG, "Failed to inspect underlying physical network", it)
        }.getOrDefault(UnderlyingNetworkInfo())
    }

    internal fun isPhysicalInternetNetwork(caps: NetworkCapabilities?): Boolean {
        if (caps == null) return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
    }

    internal fun pickBestNetwork(networks: Map<Network, NetworkCapabilities>): Network? {
        if (networks.isEmpty()) return null
        return networks.entries.maxByOrNull { (_, caps) -> networkScore(caps) }?.key
    }

    private fun networkScore(caps: NetworkCapabilities): Int {
        var score = 0
        if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) score += 100
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) score += 30
        else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) score += 20
        else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) score += 10
        return score
    }

    internal fun buildNetworkInfo(
        cm: ConnectivityManager,
        network: Network,
        cachedLinkProps: LinkProperties? = null,
    ): UnderlyingNetworkInfo {
        val lp = cachedLinkProps ?: runCatching { cm.getLinkProperties(network) }.getOrNull()
        return UnderlyingNetworkInfo(
            network = network,
            dnsServers = extractValidDnsServers(lp),
            privateDnsHost = extractPrivateDnsHost(lp),
        )
    }

    internal fun extractValidDnsServers(lp: LinkProperties?): List<String> {
        if (lp == null) return emptyList()
        val v4 = LinkedHashSet<String>()
        val v6 = LinkedHashSet<String>()
        for (addr in lp.dnsServers) {
            if (!isUsableSystemDns(addr)) continue
            val host = addr.hostAddress?.substringBefore('%')?.trim().orEmpty()
            if (host.isEmpty()) continue
            when (addr) {
                is Inet4Address -> v4.add(host)
                is Inet6Address -> v6.add(host)
            }
        }
        // Prefer IPv4 upstream DNS first for fast, reliable Mihomo bootstrapping on dual-stack mobile links.
        val merged = ArrayList<String>(v4.size + v6.size)
        merged.addAll(v4)
        merged.addAll(v6)
        return merged
    }

    internal fun extractPrivateDnsHost(lp: LinkProperties?): String {
        if (lp == null || Build.VERSION.SDK_INT < Build.VERSION_CODES.P) return ""
        return if (lp.isPrivateDnsActive) lp.privateDnsServerName?.trim().orEmpty() else ""
    }

    private fun isUsableSystemDns(addr: InetAddress): Boolean {
        if (addr.isLoopbackAddress || addr.isAnyLocalAddress || addr.isLinkLocalAddress || addr.isMulticastAddress) {
            return false
        }
        val bytes = addr.address
        if (bytes.size == 4) {
            val b0 = bytes[0].toInt() and 0xFF
            val b1 = bytes[1].toInt() and 0xFF
            // Exclude RFC 2544 benchmark / Mihomo Fake-IP & Glash TUN 198.18.0.0/15 (covers 198.19.0.2).
            if (b0 == 198 && (b1 == 18 || b1 == 19)) return false
        } else if (bytes.size == 16) {
            // Exclude Glash virtual IPv6 VPN subnet fdfe:dcba:9876::/48.
            if ((bytes[0].toInt() and 0xFF) == 0xFD &&
                (bytes[1].toInt() and 0xFF) == 0xFE &&
                (bytes[2].toInt() and 0xFF) == 0xDC &&
                (bytes[3].toInt() and 0xFF) == 0xBA &&
                (bytes[4].toInt() and 0xFF) == 0x98 &&
                (bytes[5].toInt() and 0xFF) == 0x76
            ) {
                return false
            }
        }
        return true
    }
}

/**
 * Passively observes physical (non-VPN) Android networks via [ConnectivityManager.registerNetworkCallback]
 * so `GlashVpnService` keeps `setUnderlyingNetworks` bound to the active Wi-Fi/cellular link and
 * forwards live ISP/router DNS changes to `libglashd.so`.
 */
internal class UnderlyingNetworkTracker(
    context: Context,
    private val onChanged: (UnderlyingNetworkInfo) -> Unit,
) {
    private val cm = context.applicationContext.getSystemService(ConnectivityManager::class.java)
    private val lock = Any()
    private val networks = LinkedHashMap<Network, NetworkCapabilities>()
    private val linkProps = LinkedHashMap<Network, LinkProperties>()
    private var registered = false
    private var lastSignature: Triple<Long?, List<String>, String>? = null

    private val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            val manager = cm ?: return
            val caps = runCatching { manager.getNetworkCapabilities(network) }.getOrNull() ?: return
            if (!AndroidNetworkCompat.isPhysicalInternetNetwork(caps)) return
            synchronized(lock) { networks[network] = caps }
            dispatchIfChanged()
        }

        override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
            synchronized(lock) {
                if (AndroidNetworkCompat.isPhysicalInternetNetwork(networkCapabilities)) {
                    networks[network] = networkCapabilities
                } else {
                    networks.remove(network)
                    linkProps.remove(network)
                }
            }
            dispatchIfChanged()
        }

        override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) {
            synchronized(lock) {
                if (networks.containsKey(network)) {
                    linkProps[network] = linkProperties
                }
            }
            dispatchIfChanged()
        }

        override fun onLost(network: Network) {
            synchronized(lock) {
                networks.remove(network)
                linkProps.remove(network)
            }
            dispatchIfChanged()
        }
    }

    fun start(initial: UnderlyingNetworkInfo? = null) {
        val manager = cm ?: return
        synchronized(lock) {
            if (registered) return
            lastSignature = initial?.let { Triple(it.network?.networkHandle, it.dnsServers, it.privateDnsHost) }
            networks.clear()
            linkProps.clear()
            val req = NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build()
            runCatching {
                manager.registerNetworkCallback(req, callback)
                registered = true
            }.onFailure {
                Log.w(TAG, "Failed to register underlying network callback", it)
            }
        }
    }

    fun stop() {
        val manager = cm ?: return
        synchronized(lock) {
            if (!registered) return
            registered = false
            networks.clear()
            linkProps.clear()
            lastSignature = null
            runCatching { manager.unregisterNetworkCallback(callback) }
        }
    }

    private fun dispatchIfChanged() {
        val manager = cm ?: return
        val (best, cachedLP) = synchronized(lock) {
            if (!registered) return
            val b = AndroidNetworkCompat.pickBestNetwork(networks)
            b to (b?.let { linkProps[it] })
        }
        val info = if (best != null) {
            AndroidNetworkCompat.buildNetworkInfo(manager, best, cachedLP)
        } else {
            UnderlyingNetworkInfo()
        }
        val sig = Triple(info.network?.networkHandle, info.dnsServers, info.privateDnsHost)
        val emit = synchronized(lock) {
            if (!registered || sig == lastSignature) {
                false
            } else {
                lastSignature = sig
                true
            }
        }
        if (emit) {
            onChanged(info)
        }
    }

    companion object {
        private const val TAG = "UnderlyingNetTracker"
    }
}
