package dev.glash.android

import android.app.Activity
import android.app.Dialog
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.os.Build
import android.text.TextUtils
import android.util.Log
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.annotation.StringRes
import androidx.lifecycle.LifecycleCoroutineScope
import com.google.android.material.materialswitch.MaterialSwitch
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

object NativeSettingsDialog {

    private const val TAG = "NativeSettingsDialog"
    private var showing = false

    fun show(
        context: Context,
        scope: LifecycleCoroutineScope,
        initialSnapshot: DaemonSnapshot,
        isDarkTheme: Boolean,
        onDialogCreated: (Dialog) -> Unit = {},
        onRequestLogs: ((String) -> Unit) -> Unit,
        onSettingsSaved: (changed: Boolean) -> Unit,
        onReloadPanel: () -> Unit,
        onRestartDaemon: () -> Unit,
    ) {
        if (showing) return
        val host = context as? Activity
        if (host != null && (host.isFinishing || host.isDestroyed)) return
        showing = true

        var snapshotJob: Job? = null
        try {
            val prefs = GlashApp.instance.prefs
            val palette = GlashSheetPalette.of(isDarkTheme)
            val root = GlashSheetUi.createSheetRoot(context, palette)

            var latestSnapshot = initialSnapshot
            val statusBadge = GlashSheetUi.statusBadge(
                context = context,
                labelRes = if (initialSnapshot.tunAttached) R.string.settings_tun_attached else R.string.settings_tun_standby,
                active = initialSnapshot.tunAttached,
                palette = palette,
            )
            root.addView(GlashSheetUi.sheetHeader(context, R.string.settings_title, statusBadge, palette))

            val canBypassLan = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU
            val swBypassLan = GlashSheetUi.styledSwitch(context, prefs.bypassLan, canBypassLan, palette)
            val swIpv6 = GlashSheetUi.styledSwitch(context, prefs.enableIPv6, enabled = true, palette = palette)

            root.addView(LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                background = GlashSheetUi.roundRect(context, palette.card, 16f, palette.border, 1f)
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                    topMargin = GlashSheetUi.dp(context, 14f)
                }
                addView(buildSwitchRow(context, R.string.settings_bypass_lan_title, R.string.settings_bypass_lan_desc, swBypassLan, canBypassLan, palette))
                addView(View(context).apply {
                    setBackgroundColor(palette.border)
                    layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, GlashSheetUi.dp(context, 1f)).apply {
                        marginStart = GlashSheetUi.dp(context, 16f)
                        marginEnd = GlashSheetUi.dp(context, 16f)
                    }
                })
                addView(buildSwitchRow(context, R.string.settings_ipv6_title, R.string.settings_ipv6_desc, swIpv6, true, palette))
            })

            val coreValView = createMetricValueView(context, palette)
            val dnsValView = createMetricValueView(context, palette)
            val connsValView = createMetricValueView(context, palette)
            val dnsCountValView = createMetricValueView(context, palette)

            fun bindSnapshot(snap: DaemonSnapshot) {
                latestSnapshot = snap
                statusBadge.setText(if (snap.tunAttached) R.string.settings_tun_attached else R.string.settings_tun_standby)
                statusBadge.setTextColor(if (snap.tunAttached) palette.accentText else palette.inkMuted)
                statusBadge.background = GlashSheetUi.roundRect(
                    context,
                    if (snap.tunAttached) palette.accentWash else palette.well,
                    999f,
                )
                coreValView.text = snap.mihomoVersion.ifEmpty { context.getString(R.string.settings_core_stopped) }
                dnsValView.text = snap.dnsListen
                connsValView.text = "${snap.activeTcp} / ${snap.activeUdp}"
                dnsCountValView.text = snap.totalDns.toString()
            }
            bindSnapshot(initialSnapshot)

            root.addView(LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                background = GlashSheetUi.roundRect(context, palette.card, 16f, palette.border, 1f)
                val pad = GlashSheetUi.dp(context, 14f)
                setPadding(pad, pad, pad, pad)
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                    topMargin = GlashSheetUi.dp(context, 10f)
                }
                addView(buildMetricRow(context, R.string.settings_metric_core, coreValView, R.string.settings_metric_dns, dnsValView, palette))
                addView(buildMetricRow(context, R.string.settings_metric_conns, connsValView, R.string.settings_metric_dns_count, dnsCountValView, palette).apply {
                    layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                        topMargin = GlashSheetUi.dp(context, 10f)
                    }
                })
            })

            val dialog = GlashSheetUi.buildDialog(context, palette, root)
            var openingLogs = false
            val gap = GlashSheetUi.dp(context, 8f)
            root.addView(LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                    topMargin = GlashSheetUi.dp(context, 16f)
                }
                addView(GlashSheetUi.pillButton(context, R.string.settings_logs, palette, primary = false) {
                    openingLogs = true
                    dialog.dismiss()
                    showLogs(
                        context = context,
                        version = latestSnapshot.version.ifEmpty { BuildConfig.VERSION_NAME },
                        isDarkTheme = isDarkTheme,
                        onDialogCreated = onDialogCreated,
                        onRequestLogs = onRequestLogs,
                        onRestartDaemon = onRestartDaemon,
                    )
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply { marginEnd = gap } })
                addView(GlashSheetUi.pillButton(context, R.string.action_reload, palette, primary = false) {
                    dialog.dismiss()
                    onReloadPanel()
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply { marginEnd = gap } })
                addView(GlashSheetUi.pillButton(context, R.string.action_save, palette, primary = true) {
                    val changed = prefs.bypassLan != swBypassLan.isChecked || prefs.enableIPv6 != swIpv6.isChecked
                    prefs.saveTunnelSettings(swBypassLan.isChecked, swIpv6.isChecked)
                    onSettingsSaved(changed)
                    if (changed) {
                        Toast.makeText(context, R.string.settings_updated_toast, Toast.LENGTH_SHORT).show()
                    }
                    dialog.dismiss()
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) })
            })

            dialog.setOnDismissListener {
                snapshotJob?.cancel()
                snapshotJob = null
                if (!openingLogs) {
                    showing = false
                }
            }
            onDialogCreated(dialog)
            dialog.show()

            // Observe live daemonSnapshot updates while open so async refreshInfo() updates UI immediately.
            snapshotJob = scope.launch {
                VpnClientState.daemonSnapshot.collect { snap ->
                    if (dialog.isShowing && (host == null || (!host.isFinishing && !host.isDestroyed))) {
                        bindSnapshot(snap)
                    }
                }
            }
        } catch (t: Throwable) {
            Log.w(TAG, "Failed to show NativeSettingsDialog", t)
            snapshotJob?.cancel()
            showing = false
        }
    }

    fun showLogs(
        context: Context,
        version: String,
        isDarkTheme: Boolean,
        onDialogCreated: (Dialog) -> Unit = {},
        onRequestLogs: ((String) -> Unit) -> Unit,
        onRestartDaemon: () -> Unit,
    ) {
        val host = context as? Activity
        if (host != null && (host.isFinishing || host.isDestroyed)) {
            showing = false
            return
        }
        showing = true

        try {
            val palette = GlashSheetPalette.of(isDarkTheme)
            val root = GlashSheetUi.createSheetRoot(context, palette)

            val versionPill = TextView(context).apply {
                text = version
                textSize = 11.5f
                typeface = Typeface.MONOSPACE
                setTextColor(palette.inkMuted)
                val hp = GlashSheetUi.dp(context, 9f)
                val vp = GlashSheetUi.dp(context, 4f)
                setPadding(hp, vp, hp, vp)
                background = GlashSheetUi.roundRect(context, palette.well, 999f)
            }
            root.addView(GlashSheetUi.sheetHeader(context, R.string.logs_title, versionPill, palette))

            var currentLogs = ""
            val logTextView = TextView(context).apply {
                text = "正在读取运行日志…"
                textSize = 11f
                typeface = Typeface.MONOSPACE
                setTextColor(palette.logInk)
                setTextIsSelectable(true)
                setLineSpacing(GlashSheetUi.dp(context, 2f).toFloat(), 1f)
                val p = GlashSheetUi.dp(context, 14f)
                setPadding(p, p, p, p)
            }

            val logHeight = (context.resources.displayMetrics.heightPixels * 0.42f).toInt()
                .coerceIn(GlashSheetUi.dp(context, 220f), GlashSheetUi.dp(context, 400f))
            val scroll = ScrollView(context).apply {
                isNestedScrollingEnabled = true
                background = GlashSheetUi.roundRect(context, palette.logBg, 16f, palette.border, 1f)
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, logHeight).apply {
                    topMargin = GlashSheetUi.dp(context, 14f)
                }
                addView(logTextView)
            }
            root.addView(scroll)

            val dialog = GlashSheetUi.buildDialog(context, palette, root)
            val gap = GlashSheetUi.dp(context, 8f)
            root.addView(LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                    topMargin = GlashSheetUi.dp(context, 14f)
                }
                addView(GlashSheetUi.pillButton(context, R.string.logs_copy, palette, primary = false) {
                    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                    val textToCopy = currentLogs.ifEmpty { logTextView.text?.toString().orEmpty() }
                    cm?.setPrimaryClip(ClipData.newPlainText("Glash Logs", textToCopy))
                    Toast.makeText(context, R.string.logs_copied_toast, Toast.LENGTH_SHORT).show()
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply { marginEnd = gap } })
                addView(GlashSheetUi.pillButton(context, R.string.logs_restart_daemon, palette, primary = false) {
                    dialog.dismiss()
                    onRestartDaemon()
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.15f).apply { marginEnd = gap } })
                addView(GlashSheetUi.pillButton(context, R.string.action_close, palette, primary = true) {
                    dialog.dismiss()
                }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.85f) })
            })

            dialog.setOnDismissListener {
                showing = false
            }
            onDialogCreated(dialog)
            dialog.show()

            onRequestLogs { logs ->
                if (dialog.isShowing && (host == null || (!host.isFinishing && !host.isDestroyed))) {
                    currentLogs = logs
                    logTextView.text = logs
                    scroll.post { scroll.fullScroll(View.FOCUS_DOWN) }
                }
            }
        } catch (t: Throwable) {
            Log.w(TAG, "Failed to show logs dialog", t)
            showing = false
        }
    }

    private fun buildSwitchRow(
        context: Context,
        @StringRes titleRes: Int,
        @StringRes descRes: Int,
        toggle: MaterialSwitch,
        enabled: Boolean,
        palette: GlashSheetPalette,
    ): LinearLayout {
        val hPad = GlashSheetUi.dp(context, 16f)
        val vPad = GlashSheetUi.dp(context, 13f)
        val textCol = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            alpha = if (enabled) 1f else 0.55f
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = GlashSheetUi.dp(context, 12f)
            }
            addView(TextView(context).apply {
                setText(titleRes)
                textSize = 14.5f
                typeface = GlashSheetUi.MEDIUM_TYPEFACE
                setTextColor(palette.ink)
            })
            addView(TextView(context).apply {
                setText(descRes)
                textSize = 11.5f
                setTextColor(palette.inkMuted)
            })
        }
        return LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            descendantFocusability = ViewGroup.FOCUS_BLOCK_DESCENDANTS
            setPadding(hPad, vPad, hPad, vPad)
            if (enabled) {
                background = GlashSheetUi.rippleRect(context, Color.TRANSPARENT, palette.ripple, 14f)
                setOnClickListener { view ->
                    toggle.isChecked = !toggle.isChecked
                    view.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                }
            }
            addView(textCol)
            addView(toggle)
        }
    }

    private fun createMetricValueView(context: Context, palette: GlashSheetPalette): TextView = TextView(context).apply {
        textSize = 12.5f
        typeface = Typeface.MONOSPACE
        setTextColor(palette.ink)
        isSingleLine = true
        ellipsize = TextUtils.TruncateAt.END
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
            topMargin = GlashSheetUi.dp(context, 2f)
        }
    }

    private fun buildMetricRow(
        context: Context,
        @StringRes labelARes: Int,
        valAView: TextView,
        @StringRes labelBRes: Int,
        valBView: TextView,
        palette: GlashSheetPalette,
    ): LinearLayout {
        fun cell(@StringRes labelRes: Int, valueView: TextView) = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            addView(TextView(context).apply {
                setText(labelRes)
                textSize = 11f
                setTextColor(palette.inkMuted)
            })
            addView(valueView)
        }
        return LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            addView(cell(labelARes, valAView).apply {
                (layoutParams as LinearLayout.LayoutParams).marginEnd = GlashSheetUi.dp(context, 10f)
            })
            addView(cell(labelBRes, valBView))
        }
    }
}
