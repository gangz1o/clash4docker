package dev.glash.android

import android.Manifest
import android.app.Activity
import android.app.Dialog
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Color
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.view.HapticFeedbackConstants
import android.view.View
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.graphics.toColorInt
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.google.android.material.button.MaterialButton
import kotlinx.coroutines.launch

class MainActivity : AppCompatActivity(), AndroidJsBridge.Host, GlashApp.UiTrimListener, WebViewManager.Callbacks {

    private lateinit var contentRoot: View
    private lateinit var webViewContainer: FrameLayout
    private lateinit var loadingOverlay: LinearLayout
    private lateinit var loadingSpinner: ProgressBar
    private lateinit var loadingText: TextView
    private lateinit var btnRetryBoot: MaterialButton

    private lateinit var vpnClient: VpnServiceClient
    private lateinit var webManager: WebViewManager
    private lateinit var apkInstaller: ApkInstaller

    private var activeDialog: Dialog? = null
    private var isDarkTheme = false
    private var fileUploadCallback: ValueCallback<Array<Uri>>? = null
    private var pendingVpnStartAfterNotif = false
    private var lastShownVpnError = ""
    private var loadedBootNonce = ""
    private var currentBootUrl = ""
    private var pendingRestartDaemon = false

    private val vpnPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
            if (res.resultCode == Activity.RESULT_OK) GlashVpnService.start(this)
            else Toast.makeText(this, "未授予 VPN 权限", Toast.LENGTH_SHORT).show()
        }

    private val notifPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { _ ->
            if (pendingVpnStartAfterNotif) {
                pendingVpnStartAfterNotif = false
                proceedStartVpn()
            }
        }

    private val unknownSourcesLauncher =
        registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
            if (::apkInstaller.isInitialized) apkInstaller.onUnknownSourcesResult()
        }

    private val fileChooserLauncher =
        registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
            val cb = fileUploadCallback ?: return@registerForActivityResult
            fileUploadCallback = null
            val uris = res.data?.takeIf { res.resultCode == Activity.RESULT_OK }
                ?.let { WebChromeClient.FileChooserParams.parseResult(res.resultCode, it) }
            cb.onReceiveValue(uris)
        }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)
        isDarkTheme = (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        setContentView(R.layout.activity_main)

        contentRoot = findViewById(android.R.id.content)
        webViewContainer = findViewById(R.id.webViewContainer)
        loadingOverlay = findViewById(R.id.loadingOverlay)
        loadingSpinner = findViewById(R.id.loadingSpinner)
        loadingText = findViewById(R.id.loadingText)
        btnRetryBoot = findViewById(R.id.btnRetryBoot)
        btnRetryBoot.setOnClickListener { startDaemonAndWebView(restart = false) }

        GlashApp.instance.registerUiTrimListener(this)
        vpnClient = VpnServiceClient(
            context = this,
            onConnected = {
                val restart = pendingRestartDaemon
                pendingRestartDaemon = false
                startDaemonAndWebView(restart = restart)
            },
        )
        webManager = WebViewManager(this, webViewContainer, jsHost = this, callbacks = this)
        apkInstaller = ApkInstaller(this, unknownSourcesLauncher)
        webManager.init(isDarkTheme)

        applyEdgeToEdgeInsets()
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (webManager.canGoBack()) webManager.goBack() else finish()
            }
        })
        observeVpnState()
        if (intent?.getBooleanExtra(EXTRA_AUTO_START_VPN, false) == true) requestStartVpn()
    }

    override fun onStart() {
        super.onStart()
        if (webManager.onStart()) {
            loadedBootNonce = ""
            currentBootUrl = ""
            showLoadingOverlay(restart = false)
        }
        vpnClient.bind()
    }

    override fun onResume() {
        super.onResume()
        webManager.onResume()
    }

    override fun onPause() {
        webManager.onPause()
        super.onPause()
    }

    override fun onStop() {
        webManager.onStop()
        vpnClient.unbind()
        super.onStop()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        if (intent.getBooleanExtra(EXTRA_AUTO_START_VPN, false)) requestStartVpn()
    }

    override fun onDestroy() {
        GlashApp.instance.registerUiTrimListener(null)
        dismissActiveDialog()
        if (::vpnClient.isInitialized) vpnClient.unbind()
        fileUploadCallback?.onReceiveValue(null)
        fileUploadCallback = null
        if (::contentRoot.isInitialized) ViewCompat.setOnApplyWindowInsetsListener(contentRoot, null)
        if (::apkInstaller.isInitialized) apkInstaller.clearPending()
        if (::webManager.isInitialized) webManager.onDestroy()
        super.onDestroy()
    }

    override fun onUiTrimMemory() {
        runIfAliveOnUi {
            if (::webManager.isInitialized) webManager.clearMemoryCache()
        }
    }

    override fun onWebPanelReady() {
        loadingOverlay.visibility = View.GONE
    }

    override fun onRendererProcessGone(recreatedInForeground: Boolean) {
        // Always invalidate cached bootUrl/nonce so recovery fetches a fresh valid nonce (no 403 blank screen).
        loadedBootNonce = ""
        currentBootUrl = ""
        if (recreatedInForeground) {
            showLoadingOverlay(restart = false)
            startDaemonAndWebView(restart = false)
        }
    }

    override fun onOpenExternalUrl(uri: Uri) {
        runCatching { startActivity(Intent(Intent.ACTION_VIEW, uri)) }
    }

    override fun onShowFileChooser(
        filePathCallback: ValueCallback<Array<Uri>>,
        fileChooserParams: WebChromeClient.FileChooserParams,
    ): Boolean {
        fileUploadCallback?.onReceiveValue(null)
        fileUploadCallback = filePathCallback
        return runCatching { fileChooserLauncher.launch(fileChooserParams.createIntent()) }
            .onFailure { fileUploadCallback = null }
            .isSuccess
    }

    private fun applyEdgeToEdgeInsets() {
        ViewCompat.setOnApplyWindowInsetsListener(contentRoot) { _, insets ->
            val sysBars = insets.getInsets(WindowInsetsCompat.Type.systemBars())
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            val density = resources.displayMetrics.density.coerceAtLeast(1f)
            webManager.updateSafeAreaInsets(
                topDp = sysBars.top / density,
                bottomDp = maxOf(sysBars.bottom, ime.bottom) / density,
            )
            insets
        }
    }

    private fun observeVpnState() {
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.RESUMED) {
                VpnClientState.vpnState.collect { vpn ->
                    webManager.pushVpnState(vpn)
                    if (vpn.status == VpnStatus.ERROR && vpn.errorMessage.isNotEmpty()) {
                        if (vpn.errorMessage != lastShownVpnError) {
                            lastShownVpnError = vpn.errorMessage
                            Toast.makeText(this@MainActivity, vpn.errorMessage, Toast.LENGTH_SHORT).show()
                        }
                    } else {
                        lastShownVpnError = ""
                    }
                }
            }
        }
    }

    private fun showLoadingOverlay(restart: Boolean) {
        loadingOverlay.visibility = View.VISIBLE
        loadingSpinner.visibility = View.VISIBLE
        loadingText.setText(if (restart) R.string.status_restarting_daemon else R.string.status_starting_glash)
        btnRetryBoot.visibility = View.GONE
    }

    private fun startDaemonAndWebView(restart: Boolean) {
        if (!vpnClient.isConnected) {
            pendingRestartDaemon = restart
            showLoadingOverlay(restart)
            vpnClient.bind()
            return
        }
        if (restart || !webManager.isWebLoaded) {
            showLoadingOverlay(restart)
        }
        vpnClient.ensureDaemon(restart = restart) { reply ->
            runIfAliveOnUi {
                if (reply.success) {
                    currentBootUrl = reply.bootUrl
                    if (restart || !webManager.isWebLoaded || loadedBootNonce != reply.bootNonce) {
                        loadedBootNonce = reply.bootNonce
                        reloadPanelUrl()
                    } else {
                        loadingOverlay.visibility = View.GONE
                        webManager.pushVpnState()
                    }
                } else {
                    loadingOverlay.visibility = View.VISIBLE
                    loadingSpinner.visibility = View.GONE
                    loadingText.text = reply.error.ifEmpty { getString(R.string.error_daemon_boot_failed) }
                    btnRetryBoot.visibility = View.VISIBLE
                }
            }
        }
    }

    private fun reloadPanelUrl() {
        if (isDestroyed) return
        if (currentBootUrl.isEmpty()) {
            startDaemonAndWebView(restart = false)
            return
        }
        webManager.loadUrl(currentBootUrl)
    }

    private fun requestStartVpn() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            pendingVpnStartAfterNotif = true
            notifPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            return
        }
        proceedStartVpn()
    }

    private fun proceedStartVpn() {
        val intent = VpnService.prepare(this)
        if (intent != null) vpnPermissionLauncher.launch(intent) else GlashVpnService.start(this)
    }

    private fun setActiveDialog(dialog: Dialog?) {
        val prev = activeDialog
        if (prev != null && prev !== dialog) runCatching { if (prev.isShowing) prev.dismiss() }
        activeDialog = dialog
    }

    private fun dismissActiveDialog() {
        val dlg = activeDialog
        activeDialog = null
        if (dlg != null) runCatching { if (dlg.isShowing) dlg.dismiss() }
    }

    private inline fun runIfAliveOnUi(crossinline block: () -> Unit) {
        runOnUiThread { if (!isFinishing && !isDestroyed) block() }
    }

    override fun onJsToggleVpn() = runIfAliveOnUi {
        val s = VpnClientState.vpnState.value.status
        if (s == VpnStatus.RUNNING || s == VpnStatus.STARTING) vpnClient.stopVpn() else requestStartVpn()
    }

    override fun onJsOpenAppBypass() = runIfAliveOnUi {
        val prefs = GlashApp.instance.prefs
        AppBypassDialog.show(
            context = this,
            scope = lifecycleScope,
            prefs = prefs,
            isDarkTheme = isDarkTheme,
            onDialogCreated = { setActiveDialog(it) },
            onSaved = {
                vpnClient.syncPrefs(prefs, reloadIfRunning = true)
                Toast.makeText(this, "已保存分应用代理规则", Toast.LENGTH_SHORT).show()
                webManager.pushVpnState()
            },
        )
    }

    override fun onJsOpenNativeSettings() = runIfAliveOnUi {
        val prefs = GlashApp.instance.prefs
        vpnClient.refreshInfo()
        NativeSettingsDialog.show(
            context = this,
            scope = lifecycleScope,
            initialSnapshot = VpnClientState.daemonSnapshot.value,
            isDarkTheme = isDarkTheme,
            onDialogCreated = { setActiveDialog(it) },
            onRequestLogs = { cb -> vpnClient.requestLogs(cb) },
            onSettingsSaved = { changed -> vpnClient.syncPrefs(prefs, reloadIfRunning = changed) },
            onReloadPanel = { reloadPanelUrl() },
            onRestartDaemon = { startDaemonAndWebView(restart = true) },
        )
    }

    override fun onJsSyncTheme(theme: String) = runIfAliveOnUi {
        isDarkTheme = theme == "dark"
        val bgColor = if (isDarkTheme) "#080A0F".toColorInt() else "#F1F3F6".toColorInt()
        contentRoot.setBackgroundColor(bgColor)
        webManager.applyTheme(isDarkTheme)
        WindowInsetsControllerCompat(window, window.decorView).apply {
            isAppearanceLightStatusBars = !isDarkTheme
            isAppearanceLightNavigationBars = !isDarkTheme
        }
    }

    override fun onJsHaptic(kind: String) = runIfAliveOnUi {
        val code = when (kind) {
            "tick" -> HapticFeedbackConstants.CLOCK_TICK
            "confirm" -> if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) HapticFeedbackConstants.CONFIRM else HapticFeedbackConstants.CONTEXT_CLICK
            else -> HapticFeedbackConstants.CONTEXT_CLICK
        }
        webManager.performHaptic(code)
    }

    override fun onJsInstallApk(path: String) = runIfAliveOnUi {
        if (::apkInstaller.isInitialized) apkInstaller.install(path)
    }

    companion object {
        const val EXTRA_AUTO_START_VPN = "extra_auto_start_vpn"
    }
}
