package dev.glash.android

import android.annotation.SuppressLint
import android.app.Activity
import android.content.MutableContextWrapper
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.core.graphics.toColorInt
import androidx.core.net.toUri
import org.json.JSONObject
import java.util.Locale

/**
 * Encapsulates WebView lifecycle, MutableContextWrapper isolation, visibility suspension,
 * safe-area CSS injection, and `onRenderProcessGone` recovery for [MainActivity].
 */
internal class WebViewManager(
    private val activity: Activity,
    private val container: FrameLayout,
    private val jsHost: AndroidJsBridge.Host,
    private val callbacks: Callbacks,
) {
    interface Callbacks {
        fun onWebPanelReady()
        fun onRendererProcessGone(recreatedInForeground: Boolean)
        fun onOpenExternalUrl(uri: Uri)
        fun onShowFileChooser(
            filePathCallback: ValueCallback<Array<Uri>>,
            fileChooserParams: WebChromeClient.FileChooserParams,
        ): Boolean
    }

    private val mainHandler = Handler(Looper.getMainLooper())
    private var pendingPauseTimersRunnable: Runnable? = null

    private var webView: WebView? = null
    private var contextWrapper: MutableContextWrapper? = null
    private var isDarkTheme = false

    var isWebLoaded: Boolean = false
        private set
    private var webViewDestroyed = true
    private var webViewNeedsRecreate = false
    private var webTimersPaused = false
    private var isActivityStarted = false
    private var isActivityResumed = false

    @Volatile private var safeTopDp: Float = 0f
    @Volatile private var safeBottomDp: Float = 0f
    private var lastInjectedTopDp: Float = Float.NaN
    private var lastInjectedBottomDp: Float = Float.NaN

    fun init(initialDarkTheme: Boolean) {
        isDarkTheme = initialDarkTheme
        createAndAttach()
    }

    fun onStart(): Boolean {
        isActivityStarted = true
        cancelPendingPauseTimers()
        val recreated = if (webViewNeedsRecreate) {
            webViewNeedsRecreate = false
            createAndAttach()
            true
        } else {
            false
        }
        webView?.takeIf { !webViewDestroyed }?.let { wv ->
            wv.resumeTimers()
            webTimersPaused = false
        }
        return recreated
    }

    fun onResume() {
        isActivityResumed = true
        cancelPendingPauseTimers()
        webView?.takeIf { !webViewDestroyed }?.let { wv ->
            wv.resumeTimers()
            webTimersPaused = false
            wv.onResume()
            if (isWebLoaded) {
                wv.evaluateJavascript("window.__glashOnAndroidVisibility?.(true);", null)
            }
        }
    }

    fun onPause() {
        isActivityResumed = false
        webView?.takeIf { !webViewDestroyed }?.onPause()
    }

    fun onStop() {
        isActivityStarted = false
        isActivityResumed = false
        suspendForBackground(force = false)
    }

    fun onDestroy() {
        isActivityStarted = false
        isActivityResumed = false
        cancelPendingPauseTimers()
        mainHandler.removeCallbacksAndMessages(null)
        destroyWebView()
    }

    fun canGoBack(): Boolean = webView?.takeIf { !webViewDestroyed }?.canGoBack() == true

    fun goBack() {
        webView?.takeIf { !webViewDestroyed }?.goBack()
    }

    fun loadUrl(url: String) {
        val wv = webView ?: return
        if (webViewDestroyed || activity.isDestroyed) return
        isWebLoaded = false
        lastInjectedTopDp = Float.NaN
        lastInjectedBottomDp = Float.NaN
        wv.loadUrl(url)
    }

    fun clearMemoryCache() {
        webView?.takeIf { !webViewDestroyed }?.clearCache(false)
    }

    fun applyTheme(dark: Boolean) {
        isDarkTheme = dark
        val bgColor = if (dark) "#080A0F".toColorInt() else "#F1F3F6".toColorInt()
        container.setBackgroundColor(bgColor)
        webView?.takeIf { !webViewDestroyed }?.setBackgroundColor(bgColor)
    }

    fun performHaptic(code: Int) {
        webView?.takeIf { !webViewDestroyed }?.performHapticFeedback(code)
    }

    fun updateSafeAreaInsets(topDp: Float, bottomDp: Float) {
        safeTopDp = topDp
        safeBottomDp = bottomDp
        if (isWebLoaded) {
            injectSafeAreaCss(force = false)
        }
    }

    fun pushVpnState(vpn: VpnRuntimeState = VpnClientState.vpnState.value) {
        if (!isWebLoaded) return
        val quoted = JSONObject.quote(AndroidJsBridge.buildVpnStateJson(vpn))
        evalJs("window.__glashOnAndroidVpn && window.__glashOnAndroidVpn($quoted);")
    }

    private fun cancelPendingPauseTimers() {
        pendingPauseTimersRunnable?.let { mainHandler.removeCallbacks(it) }
        pendingPauseTimersRunnable = null
    }

    private fun suspendForBackground(force: Boolean) {
        val wv = webView ?: return
        if (webViewDestroyed || activity.isDestroyed) return
        if (!force && webTimersPaused) return

        val pauseNow = Runnable {
            pendingPauseTimersRunnable = null
            if (!webViewDestroyed && !activity.isDestroyed && !isActivityStarted) {
                if (!webTimersPaused) {
                    webView?.pauseTimers()
                    webTimersPaused = true
                }
            }
        }

        if (isWebLoaded) {
            cancelPendingPauseTimers()
            pendingPauseTimersRunnable = pauseNow
            mainHandler.postDelayed(pauseNow, PAUSE_TIMERS_FALLBACK_MS)
            wv.evaluateJavascript("window.__glashOnAndroidVisibility?.(false);") {
                mainHandler.removeCallbacks(pauseNow)
                pauseNow.run()
            }
        } else {
            pauseNow.run()
        }
    }

    private fun createAndAttach() {
        destroyWebView()
        val wrapper = MutableContextWrapper(activity)
        contextWrapper = wrapper
        val wv = WebView(wrapper).apply {
            layoutParams = FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            setBackgroundColor(if (isDarkTheme) "#080A0F".toColorInt() else "#F1F3F6".toColorInt())
            visibility = View.INVISIBLE
        }
        webView = wv
        webViewDestroyed = false
        isWebLoaded = false
        lastInjectedTopDp = Float.NaN
        lastInjectedBottomDp = Float.NaN
        container.addView(wv)
        configureWebView(wv)
    }

    private fun destroyWebView() {
        isWebLoaded = false
        webViewDestroyed = true
        val wv = webView
        webView = null
        if (wv != null) {
            wv.removeJavascriptInterface(AndroidJsBridge.JS_NAME)
            wv.stopLoading()
            wv.webChromeClient = null
            wv.webViewClient = WebViewClient()
            wv.setDownloadListener(null)
            (wv.parent as? ViewGroup)?.removeView(wv)
            wv.removeAllViews()
            wv.destroy()
        }
        contextWrapper?.baseContext = activity.applicationContext
        contextWrapper = null
    }

    private fun evalJs(script: String) {
        val wv = webView ?: return
        if (webViewDestroyed || activity.isDestroyed) return
        wv.post {
            if (!webViewDestroyed && !activity.isDestroyed && webView === wv) {
                wv.evaluateJavascript(script, null)
            }
        }
    }

    private fun injectSafeAreaCss(force: Boolean) {
        if (!force && (!isWebLoaded || (safeTopDp == lastInjectedTopDp && safeBottomDp == lastInjectedBottomDp))) {
            return
        }
        lastInjectedTopDp = safeTopDp
        lastInjectedBottomDp = safeBottomDp
        val topPx = String.format(Locale.US, "%.1fpx", safeTopDp)
        val bottomPx = String.format(Locale.US, "%.1fpx", safeBottomDp)
        evalJs(
            "(function(){var r=document.documentElement;if(!r)return;" +
                "r.style.setProperty('--safe-top','$topPx');" +
                "r.style.setProperty('--safe-bottom','$bottomPx');})();",
        )
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun configureWebView(wv: WebView) {
        CookieManager.getInstance().apply {
            setAcceptCookie(true)
            setAcceptThirdPartyCookies(wv, false)
        }
        wv.overScrollMode = View.OVER_SCROLL_NEVER
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            wv.setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_BOUND, true)
        }
        wv.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            cacheMode = WebSettings.LOAD_NO_CACHE
            allowFileAccess = false
            allowContentAccess = true
            builtInZoomControls = false
            displayZoomControls = false
            useWideViewPort = true
            loadWithOverviewMode = true
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            userAgentString = "$userAgentString GlashAndroid/${BuildConfig.VERSION_NAME}"
        }
        wv.addJavascriptInterface(AndroidJsBridge(jsHost), AndroidJsBridge.JS_NAME)
        wv.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val uri = request.url ?: return false
                val host = uri.host?.lowercase(Locale.ROOT).orEmpty()
                if (host == "127.0.0.1" || host == "localhost") return false
                if (uri.scheme == "http" || uri.scheme == "https") {
                    callbacks.onOpenExternalUrl(uri)
                    return true
                }
                return false
            }

            override fun onPageFinished(view: WebView, url: String?) {
                super.onPageFinished(view, url)
                if (webViewDestroyed || activity.isDestroyed || view !== webView) return
                if (url?.startsWith(VpnClientState.listenBaseUrl) == true) {
                    isWebLoaded = true
                    view.visibility = View.VISIBLE
                    callbacks.onWebPanelReady()
                    injectSafeAreaCss(force = true)
                    pushVpnState()
                    view.evaluateJavascript(AndroidJsBridge.SYNC_THEME_JS, null)
                    when {
                        isActivityResumed -> view.evaluateJavascript("window.__glashOnAndroidVisibility?.(true);", null)
                        !isActivityStarted -> suspendForBackground(force = true)
                    }
                }
            }

            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                if (view !== webView) return true
                val crashed = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) detail.didCrash() else false
                Log.w(TAG, "WebView render process gone (didCrash=$crashed); recovering cleanly")
                if (!webViewDestroyed && !activity.isDestroyed) {
                    destroyWebView()
                    if (isActivityStarted) {
                        createAndAttach()
                        callbacks.onRendererProcessGone(recreatedInForeground = true)
                    } else {
                        webViewNeedsRecreate = true
                        callbacks.onRendererProcessGone(recreatedInForeground = false)
                    }
                }
                return true
            }
        }
        wv.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(
                webView: WebView,
                filePathCallback: ValueCallback<Array<Uri>>,
                fileChooserParams: FileChooserParams,
            ): Boolean = callbacks.onShowFileChooser(filePathCallback, fileChooserParams)
        }
        wv.setDownloadListener { url, _, _, _, _ ->
            if (url.startsWith("http://") || url.startsWith("https://")) {
                callbacks.onOpenExternalUrl(url.toUri())
            }
        }
    }

    companion object {
        private const val TAG = "GlashWebViewManager"
        private const val PAUSE_TIMERS_FALLBACK_MS = 150L
    }
}
