package dev.glash.android

import android.os.Build
import android.system.Os
import android.system.OsConstants
import java.io.File
import java.security.SecureRandom
import java.util.concurrent.TimeUnit

/**
 * Low-level OS process, PID file, and orphan cleanup helpers for [DaemonController].
 */
internal object DaemonProcessUtils {

    private val PID_REGEX = Regex("""pid=(\d+)""")
    const val POST_KILL_REAP_TIMEOUT_MS = 500L

    fun isProcessAlive(proc: Process): Boolean = try {
        proc.exitValue()
        false
    } catch (_: IllegalThreadStateException) {
        true
    }

    fun waitForProcessExit(proc: Process, timeoutMs: Long): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            return runCatching { proc.waitFor(timeoutMs, TimeUnit.MILLISECONDS) }
                .getOrDefault(!isProcessAlive(proc))
        }
        val deadline = System.currentTimeMillis() + timeoutMs
        while (isProcessAlive(proc) && System.currentTimeMillis() < deadline) {
            if (!sleepQuietly(50L)) break
        }
        return !isProcessAlive(proc)
    }

    fun forceDestroyProcess(proc: Process) {
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                proc.destroyForcibly()
            } else {
                val pid = extractPid(proc)
                if (pid != null && pid > 1) Os.kill(pid, OsConstants.SIGKILL) else proc.destroy()
            }
        }
    }

    fun writePidFile(file: File, proc: Process) {
        val pid = extractPid(proc) ?: return
        runCatching { file.writeText(pid.toString(), Charsets.UTF_8) }
    }

    fun terminateStalePidFile(
        file: File,
        expectedSubstr: String,
        waitMs: Long,
        onLog: (String) -> Unit,
    ) {
        if (!file.exists()) return
        val pid = runCatching { file.readText(Charsets.UTF_8).trim().toIntOrNull() }.getOrNull()
        if (pid != null && pid > 1 && pid != android.os.Process.myPid() && matchesProcCmdline(pid, expectedSubstr)) {
            onLog("[android] 清理残留进程 $expectedSubstr (pid=$pid)")
            runCatching { Os.kill(pid, OsConstants.SIGTERM) }
            val deadline = System.currentTimeMillis() + waitMs
            while (System.currentTimeMillis() < deadline && matchesProcCmdline(pid, expectedSubstr)) {
                if (!sleepQuietly(50L)) break
            }
            if (matchesProcCmdline(pid, expectedSubstr)) {
                runCatching { Os.kill(pid, OsConstants.SIGKILL) }
                val reapUntil = System.currentTimeMillis() + POST_KILL_REAP_TIMEOUT_MS
                while (System.currentTimeMillis() < reapUntil && matchesProcCmdline(pid, expectedSubstr)) {
                    if (!sleepQuietly(25L)) break
                }
            }
        }
        runCatching { file.delete() }
    }

    fun sleepQuietly(ms: Long): Boolean = try {
        Thread.sleep(ms)
        true
    } catch (_: InterruptedException) {
        Thread.currentThread().interrupt()
        false
    }

    fun generateNonce(): String {
        val bytes = ByteArray(24)
        SecureRandom().nextBytes(bytes)
        return bytes.joinToString("") { "%02x".format(it) }
    }

    private fun extractPid(proc: Process): Int? =
        PID_REGEX.find(proc.toString())?.groupValues?.getOrNull(1)?.toIntOrNull()

    private fun matchesProcCmdline(pid: Int, expectedSubstr: String): Boolean =
        runCatching { File("/proc/$pid/cmdline").readText(Charsets.UTF_8).contains(expectedSubstr) }
            .getOrDefault(false)
}
