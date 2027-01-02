package dev.glash.android

import android.net.LocalSocket
import android.net.LocalSocketAddress
import kotlinx.coroutines.delay
import org.json.JSONObject
import java.io.File
import java.io.FileDescriptor

data class TunStats(
    val attached: Boolean = false,
    val mtu: Int = GlashPrefs.DEFAULT_MTU,
    val ipv6: Boolean = false,
    val dnsTarget: String = GlashPrefs.DEFAULT_DNS_LISTEN,
    val activeTcp: Long = 0,
    val activeUdp: Long = 0,
    val totalTcp: Long = 0,
    val totalUdp: Long = 0,
    val totalDns: Long = 0,
    val bytesTx: Long = 0,
    val bytesRx: Long = 0,
    val lastError: String = "",
)

/**
 * Unix domain socket (`glash-tun.sock`) client for `libglashd.so`.
 * Supports ATTACH (+ SCM_RIGHTS), DETACH, STATUS, PING, TRIM, SCREEN_STATE, and SHUTDOWN.
 */
internal class DaemonIpcClient(private val sockFile: File) {

    fun exists(): Boolean = sockFile.exists()

    fun path(): String = sockFile.absolutePath

    suspend fun attach(
        tunFd: FileDescriptor,
        mtu: Int,
        enableIPv6: Boolean,
        dnsListen: String,
    ) {
        val waitUntil = System.currentTimeMillis() + 4_000L
        while (!sockFile.exists() && System.currentTimeMillis() < waitUntil) {
            delay(100)
        }
        if (!sockFile.exists()) {
            error("TUN IPC 套接字不存在: ${sockFile.absolutePath}")
        }

        LocalSocket(LocalSocket.SOCKET_STREAM).use { s ->
            s.connect(LocalSocketAddress(sockFile.absolutePath, LocalSocketAddress.Namespace.FILESYSTEM))
            s.soTimeout = 5_000
            s.setFileDescriptorsForSend(arrayOf(tunFd))
            val ipv6Flag = if (enableIPv6) 1 else 0
            val cmd = "ATTACH $mtu $ipv6Flag $dnsListen\n"
            s.outputStream.write(cmd.toByteArray(Charsets.UTF_8))
            s.outputStream.flush()

            val resp = s.inputStream.bufferedReader(Charsets.UTF_8).readLine()?.trim().orEmpty()
            if (resp != "OK") {
                error("TUN 挂载失败: ${resp.ifEmpty { "空响应" }}")
            }
        }
    }

    fun detach(timeoutMs: Int) {
        if (!sockFile.exists()) return
        sendCommand("DETACH", timeoutMs)
    }

    fun queryStatus(timeoutMs: Int = 1_500): TunStats? {
        if (!sockFile.exists()) return null
        val raw = sendCommand("STATUS", timeoutMs) ?: return null
        if (!raw.startsWith("{")) return null
        val obj = JSONObject(raw)
        return TunStats(
            attached = obj.optBoolean("attached", false),
            mtu = obj.optInt("mtu", GlashPrefs.DEFAULT_MTU),
            ipv6 = obj.optBoolean("ipv6", false),
            dnsTarget = obj.optString("dnsTarget", GlashPrefs.DEFAULT_DNS_LISTEN),
            activeTcp = obj.optLong("activeTcp", 0L),
            activeUdp = obj.optLong("activeUdp", 0L),
            totalTcp = obj.optLong("totalTcp", 0L),
            totalUdp = obj.optLong("totalUdp", 0L),
            totalDns = obj.optLong("totalDns", 0L),
            bytesTx = obj.optLong("bytesTx", 0L),
            bytesRx = obj.optLong("bytesRx", 0L),
            lastError = obj.optString("lastError", ""),
        )
    }

    fun sendScreenState(interactive: Boolean, timeoutMs: Int = 1_000): String? =
        sendCommand(if (interactive) "SCREEN_STATE 1" else "SCREEN_STATE 0", timeoutMs)

    fun sendSystemDns(dnsServers: List<String>, privateDnsHost: String = "", timeoutMs: Int = 1_500): String? {
        val dnsArg = dnsServers.map { it.trim() }.filter { it.isNotEmpty() }.joinToString(",").ifEmpty { "-" }
        val privArg = privateDnsHost.trim()
        val cmd = if (privArg.isNotEmpty()) "SYSTEM_DNS $dnsArg $privArg" else "SYSTEM_DNS $dnsArg"
        return sendCommand(cmd, timeoutMs)
    }

    fun sendTrim(timeoutMs: Int = 1_000): String? =
        sendCommand("TRIM", timeoutMs)

    fun sendShutdown(timeoutMs: Int = 500): String? =
        sendCommand("SHUTDOWN", timeoutMs)

    fun ping(timeoutMs: Int = 200): Boolean =
        runCatching { sendCommand("PING", timeoutMs) == "PONG" }.getOrDefault(false)

    fun deleteIfStale() {
        if (sockFile.exists() && !ping(timeoutMs = 200)) {
            runCatching { sockFile.delete() }
        }
    }

    /**
     * Sends a single-line command and returns the trimmed first response line.
     * Gracefully tolerates older daemons returning `ERR unknown command`.
     */
    private fun sendCommand(command: String, timeoutMs: Int): String? {
        if (!sockFile.exists()) return null
        return LocalSocket(LocalSocket.SOCKET_STREAM).use { s ->
            s.connect(LocalSocketAddress(sockFile.absolutePath, LocalSocketAddress.Namespace.FILESYSTEM))
            s.soTimeout = timeoutMs
            s.outputStream.write("$command\n".toByteArray(Charsets.UTF_8))
            s.outputStream.flush()
            s.inputStream.bufferedReader(Charsets.UTF_8).readLine()?.trim()
        }
    }
}
