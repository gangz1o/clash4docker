package dev.glash.android

import android.content.Context
import org.json.JSONObject
import java.io.File
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL

/**
 * Extracts bundled geodata assets into app filesDir and provides loopback HTTP helpers
 * with clean stream draining for `libglashd.so`.
 */
internal object GeodataSeeder {

    fun seedBundledGeodata(appContext: Context, geodataDir: File) {
        runCatching {
            val files = appContext.assets.list("geodata") ?: return
            for (name in files) {
                val target = File(geodataDir, name)
                if (target.exists() && target.length() > 0) continue
                val tmp = File(geodataDir, ".$name.tmp")
                appContext.assets.open("geodata/$name").use { input ->
                    tmp.outputStream().use { output -> input.copyTo(output) }
                }
                tmp.renameTo(target)
            }
        }
    }
}

internal object DaemonHttpClient {

    fun probeHealth(listenBaseUrl: String): Boolean {
        var conn: HttpURLConnection? = null
        return try {
            conn = (URL("$listenBaseUrl/healthz").openConnection() as HttpURLConnection).apply {
                connectTimeout = 1_000
                readTimeout = 1_000
                requestMethod = "GET"
            }
            val code = conn.responseCode
            drainResponseStreams(conn, code)
            code in 200..299
        } catch (_: Throwable) {
            conn?.disconnect()
            false
        }
    }

    fun fetchInfo(listenBaseUrl: String, fallback: DaemonSnapshot): DaemonSnapshot {
        var conn: HttpURLConnection? = null
        return try {
            conn = (URL("$listenBaseUrl/android/info").openConnection() as HttpURLConnection).apply {
                connectTimeout = 1_500
                readTimeout = 2_000
                requestMethod = "GET"
            }
            val code = conn.responseCode
            if (code != 200) {
                drainResponseStreams(conn, code)
                return fallback.copy(daemonRunning = true)
            }
            val raw = conn.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
            val obj = JSONObject(raw)
            val ports = obj.optJSONObject("ports")
            val tun = obj.optJSONObject("tun")
            DaemonSnapshot(
                daemonRunning = true,
                version = obj.optString("version"),
                mihomoRunning = obj.optBoolean("mihomoRunning", false),
                mihomoVersion = obj.optString("mihomoVersion"),
                mihomoError = obj.optString("mihomoError"),
                appMode = obj.optString("appMode"),
                initialized = obj.optBoolean("initialized", false),
                activeProfile = obj.optString("activeProfile"),
                proxyMode = obj.optString("proxyMode", "rule"),
                mixedPort = ports?.optInt("mixed", 0) ?: 0,
                socksPort = ports?.optInt("socks", 0) ?: 0,
                httpPort = ports?.optInt("http", 0) ?: 0,
                dnsListen = obj.optString("dnsListen", GlashPrefs.DEFAULT_DNS_LISTEN),
                tunAttached = tun?.optBoolean("attached", false) ?: false,
                activeTcp = tun?.optLong("activeTcp", 0) ?: 0,
                activeUdp = tun?.optLong("activeUdp", 0) ?: 0,
                totalDns = tun?.optLong("totalDns", 0) ?: 0,
                bytesTx = tun?.optLong("bytesTx", 0) ?: 0,
                bytesRx = tun?.optLong("bytesRx", 0) ?: 0,
                lastError = tun?.optString("lastError").orEmpty(),
            )
        } catch (_: Throwable) {
            conn?.disconnect()
            fallback.copy(daemonRunning = true)
        }
    }

    fun setProxyMode(listenBaseUrl: String, bootNonce: String, mode: String) {
        val conn = (URL("$listenBaseUrl/android/proxy-mode").openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"
            connectTimeout = 2_000
            readTimeout = 4_000
            doOutput = true
            setRequestProperty("Content-Type", "application/json")
            setRequestProperty("X-Glash-Nonce", bootNonce)
        }
        try {
            val body = JSONObject().put("mode", mode).toString().toByteArray(Charsets.UTF_8)
            conn.outputStream.use { it.write(body) }
            val code = conn.responseCode
            drainResponseStreams(conn, code)
            if (code !in 200..299) {
                error("切换代理模式失败 (HTTP $code)")
            }
        } catch (t: Throwable) {
            conn.disconnect()
            throw t
        }
    }

    private fun drainResponseStreams(conn: HttpURLConnection, responseCode: Int) {
        val stream: InputStream? = runCatching {
            if (responseCode in 200..299) conn.inputStream else conn.errorStream
        }.getOrNull()
        stream?.use { s ->
            val buf = ByteArray(1024)
            while (s.read(buf) != -1) {
                // Drain completely so HttpURLConnection can reuse the keep-alive socket.
            }
        }
    }
}
