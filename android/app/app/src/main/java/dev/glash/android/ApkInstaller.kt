package dev.glash.android

import android.app.Activity
import android.content.Intent
import android.os.Build
import android.provider.Settings
import android.util.Log
import android.widget.Toast
import androidx.activity.result.ActivityResultLauncher
import androidx.core.content.FileProvider
import androidx.core.net.toUri
import java.io.File
import java.util.Locale

/**
 * Safely launches the Android system package installer for a verified APK downloaded
 * into `filesDir/updates/` via [FileProvider], handling Android 8+ unknown-sources permission.
 */
internal class ApkInstaller(
    private val activity: Activity,
    private val unknownSourcesLauncher: ActivityResultLauncher<Intent>,
) {
    private var pendingApkFile: File? = null

    fun install(rawPath: String) {
        val apkFile = resolveValidatedApk(rawPath)
        if (apkFile == null) {
            Toast.makeText(activity, "安装包路径无效或文件不存在", Toast.LENGTH_SHORT).show()
            return
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            !activity.packageManager.canRequestPackageInstalls()
        ) {
            pendingApkFile = apkFile
            Toast.makeText(
                activity,
                "请开启「允许来自此来源的应用」，返回后将自动继续安装",
                Toast.LENGTH_LONG,
            ).show()
            val settingsIntent = Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                "package:${activity.packageName}".toUri(),
            )
            runCatching { unknownSourcesLauncher.launch(settingsIntent) }.onFailure { err ->
                pendingApkFile = null
                Log.w(TAG, "Failed to open unknown app sources settings", err)
                Toast.makeText(activity, "无法打开安装权限设置，请在系统设置中手动授权", Toast.LENGTH_SHORT).show()
            }
            return
        }

        launchSystemInstaller(apkFile)
    }

    fun onUnknownSourcesResult() {
        val file = pendingApkFile ?: return
        pendingApkFile = null
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            !activity.packageManager.canRequestPackageInstalls()
        ) {
            Toast.makeText(activity, "未授予安装未知应用权限，已取消安装", Toast.LENGTH_SHORT).show()
            return
        }
        if (file.isFile && file.length() > 0L) {
            launchSystemInstaller(file)
        }
    }

    fun clearPending() {
        pendingApkFile = null
    }

    private fun resolveValidatedApk(rawPath: String): File? {
        val trimmed = rawPath.trim()
        if (trimmed.isEmpty()) return null
        return runCatching {
            val allowedRoot = File(activity.filesDir, "updates").canonicalFile
            val candidate = File(trimmed).canonicalFile
            val rootPrefix = allowedRoot.path.trimEnd(File.separatorChar) + File.separator
            if (!candidate.path.startsWith(rootPrefix)) {
                Log.w(TAG, "Rejected APK outside updates dir: ${candidate.path}")
                return@runCatching null
            }
            if (!candidate.name.lowercase(Locale.ROOT).endsWith(".apk")) {
                return@runCatching null
            }
            if (!candidate.isFile || candidate.length() <= 0L) {
                return@runCatching null
            }
            candidate
        }.getOrNull()
    }

    private fun launchSystemInstaller(apkFile: File) {
        runCatching {
            val uri = FileProvider.getUriForFile(
                activity,
                "${activity.packageName}.fileprovider",
                apkFile,
            )
            val intent = Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(uri, APK_MIME_TYPE)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            activity.startActivity(intent)
        }.onFailure { err ->
            Log.e(TAG, "Failed to launch APK installer for ${apkFile.name}", err)
            Toast.makeText(activity, "拉起系统安装器失败: ${err.message}", Toast.LENGTH_LONG).show()
        }
    }

    companion object {
        private const val TAG = "GlashApkInstaller"
        private const val APK_MIME_TYPE = "application/vnd.android.package-archive"
    }
}
