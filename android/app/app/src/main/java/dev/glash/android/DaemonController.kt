package dev.glash.android

import android.app.ActivityManager
import android.content.Context
import android.util.Log
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.BufferedReader
import java.io.File
import java.io.FileDescriptor
import java.io.InputStreamReader
import java.util.ArrayDeque
import java.util.concurrent.Executors

data class DaemonSnapshot(
    val daemonRunning: Boolean = false,
    val version: String = "",
    val mihomoRunning: Boolean = false,
    val mihomoVersion: String = "",
    val mihomoError: String = "",
    val appMode: String = "",
    val initialized: Boolean = false,
    val activeProfile: String = "",
    val proxyMode: String = "rule",
    val mixedPort: Int = 0,
    val socksPort: Int = 0,
    val httpPort: Int = 0,
    val dnsListen: String = GlashPrefs.DEFAULT_DNS_LISTEN,
    val tunAttached: Boolean = false,
    val activeTcp: Long = 0,
    val activeUdp: Long = 0,
    val totalDns: Long = 0,
    val bytesTx: Long = 0,
    val bytesRx: Long = 0,
    val lastError: String = "",
)

class DaemonController(private val appContext: Context) {
    private val lifecycleMutex = Mutex()
    private val logLock = Any()
    private val recentLogs = ArrayDeque<String>(MAX_LOG_LINES)
    private val trimExecutor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "glashd-ipc-helper").apply { isDaemon = true }
    }

    private val ipc = DaemonIpcClient(File(appContext.filesDir, "glash-tun.sock"))
    private val configDir get() = File(appContext.filesDir, "config")
    private val geodataDir get() = File(appContext.filesDir, "geodata")
    private val hooksDir get() = File(appContext.filesDir, "hooks.d")
    private val pidFile get() = File(appContext.filesDir, "mihomo.pid")
    private val glashdPidFile get() = File(appContext.filesDir, "glashd.pid")

    @Volatile private var daemonProcess: Process? = null
    @Volatile var bootNonce: String = DaemonProcessUtils.generateNonce()
        private set

    private val _snapshot = MutableStateFlow(DaemonSnapshot())
    val snapshot: StateFlow<DaemonSnapshot> = _snapshot.asStateFlow()

    val listenBaseUrl: String = "http://${GlashPrefs.DEFAULT_LISTEN_ADDR}"
    val bootUrl: String get() = "$listenBaseUrl/android/boot?nonce=$bootNonce"

    fun isDaemonRunning(): Boolean = daemonProcess?.let(DaemonProcessUtils::isProcessAlive) == true

    fun getRecentLogs(maxChars: Int = MAX_IPC_LOGS_CHARS): String = synchronized(logLock) {
        if (recentLogs.isEmpty()) return "(暂无日志)"
        val full = recentLogs.joinToString("\n")
        if (full.length <= maxChars) full else full.substring(full.length - maxChars)
    }

    private fun appendLog(line: String) {
        val clipped = if (line.length > MAX_LOG_LINE_CHARS) line.substring(0, MAX_LOG_LINE_CHARS) + "…" else line
        synchronized(logLock) {
            if (recentLogs.size >= MAX_LOG_LINES) recentLogs.removeFirst()
            recentLogs.addLast(clipped)
        }
    }

    suspend fun ensureStarted(): Result<DaemonSnapshot> = withContext(Dispatchers.IO) {
        lifecycleMutex.withLock {
            val existing = daemonProcess
            if (existing != null &&
                DaemonProcessUtils.isProcessAlive(existing) &&
                DaemonHttpClient.probeHealth(listenBaseUrl)
            ) {
                return@withContext Result.success(fetchInfoLocked())
            }

            stopProcessLocked()
            cleanupOrphanDaemonLocked()

            val nativeDir = File(appContext.applicationInfo.nativeLibraryDir)
            val glashdBin = File(nativeDir, "libglashd.so")
            val mihomoBin = File(nativeDir, "libmihomo.so")
            if (!glashdBin.exists()) {
                val err = "未找到内置控制面二进制: ${glashdBin.absolutePath}"
                appendLog("[error] $err")
                _snapshot.value = DaemonSnapshot(lastError = err)
                return@withContext Result.failure(IllegalStateException(err))
            }

            configDir.mkdirs()
            geodataDir.mkdirs()
            hooksDir.mkdirs()
            GeodataSeeder.seedBundledGeodata(appContext, geodataDir)

            bootNonce = DaemonProcessUtils.generateNonce()
            val proc = try {
                startProcessLocked(glashdBin, mihomoBin)
            } catch (t: Throwable) {
                val err = "启动 libglashd.so 失败: ${t.message}"
                appendLog("[error] $err")
                _snapshot.value = DaemonSnapshot(lastError = err)
                return@withContext Result.failure(t)
            }
            daemonProcess = proc
            DaemonProcessUtils.writePidFile(glashdPidFile, proc)
            startLogReaderThread(proc)

            awaitDaemonReadinessLocked(proc)
        }
    }

    private fun startProcessLocked(glashdBin: File, mihomoBin: File): Process {
        val cmd = listOf(
            glashdBin.absolutePath,
            "--listen", GlashPrefs.DEFAULT_LISTEN_ADDR,
            "--internal-ctl", "127.0.0.1:19096",
            "--dns-listen", GlashPrefs.DEFAULT_DNS_LISTEN,
            "--config-dir", configDir.absolutePath,
            "--geodata-dir", geodataDir.absolutePath,
            "--hooks-dir", hooksDir.absolutePath,
            "--mihomo-bin", mihomoBin.absolutePath,
            "--pid-file", pidFile.absolutePath,
            "--tun-sock", ipc.path(),
        )
        val isLowRam = appContext.getSystemService(ActivityManager::class.java)?.isLowRamDevice == true
        val glashMemLimit = if (isLowRam) "12MiB" else "16MiB"
        val mihomoMemLimit = if (isLowRam) "48MiB" else "64MiB"
        val certEnv = AndroidNetworkCompat.resolveCertEnv(appContext.filesDir)
        val netInfo = AndroidNetworkCompat.inspectUnderlyingNetwork(appContext)
        val sysDnsCsv = netInfo.dnsServers.joinToString(",")

        appendLog(
            "[android] 启动 libglashd.so (mihomo=${mihomoBin.exists()}, lowRam=$isLowRam, " +
                "limits=$glashMemLimit/$mihomoMemLimit, cert=${certEnv.entries.joinToString(",") { "${it.key}=${it.value}" }}, " +
                "sysDNS=${sysDnsCsv.ifEmpty { "none" }}, privDNS=${netInfo.privateDnsHost.ifEmpty { "off" }})",
        )
        val pb = ProcessBuilder(cmd).directory(appContext.filesDir).redirectErrorStream(true)
        pb.environment().apply {
            put("GLASH_ANDROID_NONCE", bootNonce)
            put("GLASH_MANAGED_BY", "android-apk")
            put("HOME", appContext.filesDir.absolutePath)
            put("TMPDIR", appContext.cacheDir.absolutePath)
            put("GLASH_LOW_MEMORY", "true")
            put("GLASH_MEM_LIMIT", glashMemLimit)
            put("GLASH_GOGC", "30")
            put("MIHOMO_MEM_LIMIT", mihomoMemLimit)
            put("MIHOMO_GOGC", "40")
            put("MIHOMO_MAXPROCS", "2")
            putAll(certEnv)
            if (sysDnsCsv.isNotEmpty()) {
                put("GLASH_ANDROID_SYSTEM_DNS", sysDnsCsv)
            }
            if (netInfo.privateDnsHost.isNotEmpty()) {
                put("GLASH_ANDROID_PRIVATE_DNS", netInfo.privateDnsHost)
            }
        }
        // Keep proc.outputStream (child stdin) open intentionally for parent-death EOF detection.
        return pb.start()
    }

    private fun startLogReaderThread(proc: Process) {
        Thread({
            try {
                BufferedReader(InputStreamReader(proc.inputStream, Charsets.UTF_8)).use { reader ->
                    while (true) {
                        val line = reader.readLine() ?: break
                        Log.i(TAG, line)
                        appendLog(line)
                    }
                }
            } catch (_: Throwable) {
            }
        }, "glashd-log-reader").apply {
            isDaemon = true
            start()
        }
    }

    private suspend fun awaitDaemonReadinessLocked(proc: Process): Result<DaemonSnapshot> {
        val deadline = System.currentTimeMillis() + 12_000L
        var pollDelayMs = 50L
        while (System.currentTimeMillis() < deadline) {
            if (!DaemonProcessUtils.isProcessAlive(proc)) {
                val code = runCatching { proc.exitValue() }.getOrDefault(-1)
                stopProcessLocked()
                val err = "libglashd.so 启动后意外退出 (exit=$code)"
                appendLog("[error] $err")
                _snapshot.value = DaemonSnapshot(lastError = err)
                return Result.failure(IllegalStateException(err))
            }
            if (DaemonHttpClient.probeHealth(listenBaseUrl)) {
                return Result.success(fetchInfoLocked())
            }
            delay(pollDelayMs)
            pollDelayMs = (pollDelayMs + 50L).coerceAtMost(300L)
        }

        stopProcessLocked()
        val err = "等待本地控制面 (${GlashPrefs.DEFAULT_LISTEN_ADDR}) 就绪超时"
        appendLog("[error] $err")
        _snapshot.value = DaemonSnapshot(lastError = err)
        return Result.failure(IllegalStateException(err))
    }

    suspend fun restartDaemon(): Result<DaemonSnapshot> = withContext(Dispatchers.IO) {
        lifecycleMutex.withLock {
            runCatching { ipc.detach(timeoutMs = 1_500) }
            stopProcessLocked()
        }
        ensureStarted()
    }

    suspend fun stopDaemon() = withContext(Dispatchers.IO) {
        lifecycleMutex.withLock {
            runCatching { ipc.detach(timeoutMs = 1_500) }
            stopProcessLocked()
            _snapshot.value = DaemonSnapshot(daemonRunning = false)
        }
    }

    fun stopDaemonNonCancellableAsync() {
        val proc = daemonProcess ?: return
        Thread({
            runBlocking {
                lifecycleMutex.withLock {
                    if (daemonProcess === proc) {
                        stopProcessLocked()
                        _snapshot.value = DaemonSnapshot(daemonRunning = false)
                    }
                }
            }
        }, "glashd-destroy-stop").start()
    }

    suspend fun refreshInfo(): DaemonSnapshot = withContext(Dispatchers.IO) {
        lifecycleMutex.withLock { fetchInfoLocked() }
    }

    suspend fun attachTun(
        tunFd: FileDescriptor,
        mtu: Int,
        enableIPv6: Boolean,
        dnsListen: String = GlashPrefs.DEFAULT_DNS_LISTEN,
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            ipc.attach(tunFd, mtu, enableIPv6, dnsListen)
            appendLog("[android] 已挂载 VPN TUN (mtu=$mtu, ipv6=$enableIPv6)")
            lifecycleMutex.withLock { fetchInfoLocked() }
            Unit
        }
    }

    suspend fun detachTun() = withContext(Dispatchers.IO) {
        runCatching {
            ipc.detach(timeoutMs = 3_000)
            appendLog("[android] 已卸载 VPN TUN")
        }
        lifecycleMutex.withLock { fetchInfoLocked() }
    }

    fun detachTunBlocking(timeoutMs: Int = 1_000) {
        runCatching {
            ipc.detach(timeoutMs)
            appendLog("[android] 已卸载 VPN TUN")
        }
    }

    suspend fun queryTunStats(): TunStats? = withContext(Dispatchers.IO) {
        if (!isDaemonRunning() || !ipc.exists()) return@withContext null
        runCatching { ipc.queryStatus(timeoutMs = 1_500) }.getOrNull()?.also { stats ->
            if (isDaemonRunning()) {
                _snapshot.update { cur ->
                    cur.copy(
                        daemonRunning = true,
                        tunAttached = stats.attached,
                        activeTcp = stats.activeTcp,
                        activeUdp = stats.activeUdp,
                        totalDns = stats.totalDns,
                        bytesTx = stats.bytesTx,
                        bytesRx = stats.bytesRx,
                        lastError = stats.lastError.ifEmpty { cur.lastError },
                    )
                }
            }
        }
    }

    suspend fun sendScreenState(interactive: Boolean) = withContext(Dispatchers.IO) {
        if (isDaemonRunning() && ipc.exists()) {
            runCatching { ipc.sendScreenState(interactive) }
        }
    }

    suspend fun syncSystemDns(dnsServers: List<String>, privateDnsHost: String = "") = withContext(Dispatchers.IO) {
        if (isDaemonRunning() && ipc.exists()) {
            runCatching { ipc.sendSystemDns(dnsServers, privateDnsHost) }
        }
    }

    fun triggerTrimAsync() {
        if (!isDaemonRunning() || !ipc.exists()) return
        runCatching { trimExecutor.execute { runCatching { ipc.sendTrim() } } }
    }

    suspend fun setProxyMode(mode: String): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            DaemonHttpClient.setProxyMode(listenBaseUrl, bootNonce, mode)
            lifecycleMutex.withLock { fetchInfoLocked() }
            Unit
        }
    }

    private fun cleanupOrphanDaemonLocked() {
        if (ipc.exists()) {
            val resp = runCatching { ipc.sendShutdown(timeoutMs = 500) }.getOrNull()
            if (resp != null) {
                appendLog("[android] 向残留控制面发送 SHUTDOWN ($resp)")
                val waitUntil = System.currentTimeMillis() + 1_500L
                while (System.currentTimeMillis() < waitUntil &&
                    (ipc.exists() || DaemonHttpClient.probeHealth(listenBaseUrl))
                ) {
                    if (!DaemonProcessUtils.sleepQuietly(50L)) break
                }
            }
        }
        DaemonProcessUtils.terminateStalePidFile(glashdPidFile, "libglashd.so", 1_500L, ::appendLog)
        DaemonProcessUtils.terminateStalePidFile(pidFile, "libmihomo.so", 800L, ::appendLog)
        ipc.deleteIfStale()
    }

    private fun stopProcessLocked() {
        val proc = daemonProcess ?: return
        daemonProcess = null

        runCatching { ipc.sendShutdown(timeoutMs = 500) }
        runCatching { proc.outputStream.close() }

        try {
            proc.destroy()
            if (!DaemonProcessUtils.waitForProcessExit(proc, GRACEFUL_STOP_TIMEOUT_MS)) {
                DaemonProcessUtils.forceDestroyProcess(proc)
                DaemonProcessUtils.waitForProcessExit(proc, DaemonProcessUtils.POST_KILL_REAP_TIMEOUT_MS)
            }
        } catch (_: Throwable) {
            DaemonProcessUtils.forceDestroyProcess(proc)
            DaemonProcessUtils.waitForProcessExit(proc, DaemonProcessUtils.POST_KILL_REAP_TIMEOUT_MS)
        } finally {
            runCatching { proc.inputStream.close() }
            runCatching { proc.errorStream.close() }
            runCatching { glashdPidFile.delete() }
        }
    }

    private fun fetchInfoLocked(): DaemonSnapshot {
        val alive = daemonProcess?.let(DaemonProcessUtils::isProcessAlive) == true
        if (!alive) {
            return DaemonSnapshot(daemonRunning = false, lastError = _snapshot.value.lastError).also {
                _snapshot.value = it
            }
        }
        return DaemonHttpClient.fetchInfo(listenBaseUrl, _snapshot.value).also { _snapshot.value = it }
    }

    companion object {
        private const val TAG = "GlashDaemon"
        private const val MAX_LOG_LINES = 180
        private const val MAX_LOG_LINE_CHARS = 512
        private const val MAX_IPC_LOGS_CHARS = 64 * 1024
        private const val GRACEFUL_STOP_TIMEOUT_MS = 4_500L
    }
}
