package dev.glash.android

import android.app.Activity
import android.app.Dialog
import android.content.Context
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.graphics.Typeface
import android.os.Build
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ListView
import android.widget.TextView
import androidx.lifecycle.LifecycleCoroutineScope
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.Locale

object AppBypassDialog {

    private const val SEARCH_DEBOUNCE_MS = 150L
    private var showing = false

    fun show(
        context: Context,
        scope: LifecycleCoroutineScope,
        prefs: GlashPrefs,
        isDarkTheme: Boolean,
        onDialogCreated: (Dialog) -> Unit = {},
        onSaved: () -> Unit,
    ) {
        if (showing) return
        showing = true
        val appContext = context.applicationContext
        scope.launch {
            var dialogShown = false
            var sheetJob: Job? = null
            try {
                val selected = prefs.selectedPackages.toMutableSet()
                val apps = withContext(Dispatchers.IO) { loadInstalledApps(appContext) }
                val initialFiltered = withContext(Dispatchers.Default) {
                    filterAndSort(apps, query = "", showSystem = false, selectedSnapshot = selected.toSet())
                }

                val host = context as? Activity
                if (host != null && (host.isFinishing || host.isDestroyed)) return@launch

                val activeSheetJob = Job(scope.coroutineContext[Job]).also { job ->
                    sheetJob = job
                    job.invokeOnCompletion {
                        showing = false
                        AppBypassListAdapter.clearIconCache()
                    }
                }
                presentSheet(
                    context = context,
                    activeSheetJob = activeSheetJob,
                    prefs = prefs,
                    isDarkTheme = isDarkTheme,
                    apps = apps,
                    initialFiltered = initialFiltered,
                    selected = selected,
                    onDialogCreated = onDialogCreated,
                    onSaved = onSaved,
                )
                dialogShown = true
            } finally {
                if (!dialogShown) {
                    sheetJob?.cancel()
                    showing = false
                }
            }
        }
    }

    private fun presentSheet(
        context: Context,
        activeSheetJob: Job,
        prefs: GlashPrefs,
        isDarkTheme: Boolean,
        apps: List<AppBypassEntry>,
        initialFiltered: List<AppBypassEntry>,
        selected: MutableSet<String>,
        onDialogCreated: (Dialog) -> Unit,
        onSaved: () -> Unit,
    ) {
        val palette = GlashSheetPalette.of(isDarkTheme)
        val sheetScope = CoroutineScope(Dispatchers.Main.immediate + activeSheetJob)
        val root = GlashSheetUi.createSheetRoot(context, palette)

        var mode = prefs.splitMode
        var showSystem = false
        var filterJob: Job? = null

        val countText = TextView(context).apply {
            textSize = 11.5f
            setTextColor(palette.inkMuted)
            setPadding(GlashSheetUi.dp(context, 2f), GlashSheetUi.dp(context, 8f), 0, GlashSheetUi.dp(context, 6f))
        }
        fun updateCount() {
            countText.text = context.getString(R.string.app_bypass_selected_count, selected.size)
        }
        updateCount()

        val adapter = AppBypassListAdapter(context, sheetScope, palette, selected) { updateCount() }.apply {
            submitList(initialFiltered)
        }

        val clearPill = GlashSheetUi.pillButton(context, R.string.action_clear, palette, primary = false, compact = true) {
            if (selected.isNotEmpty()) {
                selected.clear()
                updateCount()
                adapter.notifyDataSetChanged()
            }
        }
        root.addView(GlashSheetUi.sheetHeader(context, R.string.app_bypass_title, clearPill, palette))
        root.addView(buildModeSegmentedControl(context, palette, mode) { mode = it })

        val searchClearBtn = TextView(context).apply {
            text = "✕"
            contentDescription = context.getString(R.string.app_bypass_clear_search)
            textSize = 12f
            setTextColor(palette.inkMuted)
            gravity = Gravity.CENTER
            visibility = View.GONE
            val sz = GlashSheetUi.dp(context, 28f)
            layoutParams = LinearLayout.LayoutParams(sz, sz)
        }
        val searchInput = EditText(context).apply {
            setHint(R.string.app_bypass_search_hint)
            setTextColor(palette.ink)
            setHintTextColor(palette.inkMuted)
            textSize = 13.5f
            setSingleLine(true)
            background = null
            setPadding(GlashSheetUi.dp(context, 12f), GlashSheetUi.dp(context, 9f), GlashSheetUi.dp(context, 4f), GlashSheetUi.dp(context, 9f))
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        searchClearBtn.setOnClickListener { searchInput.text?.clear() }

        val sysChip = TextView(context).apply {
            setText(R.string.app_bypass_show_system)
            textSize = 12.5f
            typeface = GlashSheetUi.MEDIUM_TYPEFACE
            gravity = Gravity.CENTER
            minHeight = GlashSheetUi.dp(context, 38f)
            val hp = GlashSheetUi.dp(context, 12f)
            setPadding(hp, 0, hp, 0)
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                marginStart = GlashSheetUi.dp(context, 8f)
            }
        }
        GlashSheetUi.applyChipStyle(context, sysChip, selected = false, palette = palette)

        root.addView(LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                topMargin = GlashSheetUi.dp(context, 10f)
            }
            addView(LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                background = GlashSheetUi.roundRect(context, palette.track, 14f, palette.border, 1f)
                setPadding(0, 0, GlashSheetUi.dp(context, 4f), 0)
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
                addView(searchInput)
                addView(searchClearBtn)
            })
            addView(sysChip)
        })
        root.addView(countText)

        val listHeight = (context.resources.displayMetrics.heightPixels * 0.44f).toInt()
            .coerceIn(GlashSheetUi.dp(context, 250f), GlashSheetUi.dp(context, 420f))
        root.addView(ListView(context).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, listHeight)
            divider = null
            dividerHeight = 0
            isNestedScrollingEnabled = true
            this.adapter = adapter
        })

        fun scheduleFilter(debounceMs: Long) {
            filterJob?.cancel()
            val rawQuery = searchInput.text?.toString()?.trim()?.lowercase(Locale.ROOT).orEmpty()
            val includeSystem = showSystem
            filterJob = sheetScope.launch {
                if (debounceMs > 0L) delay(debounceMs)
                val snap = selected.toSet()
                val filtered = withContext(Dispatchers.Default) { filterAndSort(apps, rawQuery, includeSystem, snap) }
                adapter.submitList(filtered)
            }
        }

        sysChip.setOnClickListener {
            showSystem = !showSystem
            it.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            GlashSheetUi.applyChipStyle(context, sysChip, showSystem, palette)
            scheduleFilter(0L)
        }
        searchInput.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) = Unit
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {
                searchClearBtn.visibility = if (s.isNullOrEmpty()) View.GONE else View.VISIBLE
                scheduleFilter(SEARCH_DEBOUNCE_MS)
            }
            override fun afterTextChanged(s: Editable?) = Unit
        })

        val dialog = GlashSheetUi.buildDialog(context, palette, root)
        val gap = GlashSheetUi.dp(context, 10f)
        root.addView(LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                topMargin = GlashSheetUi.dp(context, 12f)
            }
            addView(GlashSheetUi.pillButton(context, R.string.action_cancel, palette, primary = false) { dialog.dismiss() }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply { marginEnd = gap }
            })
            addView(GlashSheetUi.pillButton(context, R.string.action_save_apply, palette, primary = true) {
                prefs.saveSplitConfig(mode, selected)
                onSaved()
                dialog.dismiss()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            })
        })

        dialog.setOnDismissListener {
            activeSheetJob.cancel()
            AppBypassListAdapter.clearIconCache()
            showing = false
        }
        onDialogCreated(dialog)
        dialog.show()
    }

    private fun buildModeSegmentedControl(
        context: Context,
        palette: GlashSheetPalette,
        initialMode: String,
        onModeChanged: (String) -> Unit,
    ): LinearLayout {
        var current = initialMode
        lateinit var segBypass: TextView
        lateinit var segOnly: TextView
        fun styleSeg(tv: TextView, active: Boolean) {
            tv.setTextColor(if (active) palette.ink else palette.inkMuted)
            tv.typeface = if (active) GlashSheetUi.MEDIUM_TYPEFACE else Typeface.DEFAULT
            tv.background = if (active) GlashSheetUi.roundRect(context, palette.thumb, 11f) else null
            tv.elevation = if (active && !palette.isDark) GlashSheetUi.dp(context, 1.5f).toFloat() else 0f
        }
        fun sync() {
            val isOnly = current == GlashPrefs.SPLIT_MODE_ONLY
            styleSeg(segBypass, !isOnly)
            styleSeg(segOnly, isOnly)
        }
        fun makeSeg(labelRes: Int, target: String) = TextView(context).apply {
            setText(labelRes)
            textSize = 13f
            gravity = Gravity.CENTER
            minHeight = GlashSheetUi.dp(context, 36f)
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            setOnClickListener {
                if (current != target) {
                    current = target
                    it.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    sync()
                    onModeChanged(target)
                }
            }
        }
        segBypass = makeSeg(R.string.app_bypass_mode_bypass, GlashPrefs.SPLIT_MODE_BYPASS)
        segOnly = makeSeg(R.string.app_bypass_mode_only, GlashPrefs.SPLIT_MODE_ONLY)
        sync()
        val pad = GlashSheetUi.dp(context, 3f)
        return LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            background = GlashSheetUi.roundRect(context, palette.track, 14f)
            setPadding(pad, pad, pad, pad)
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                topMargin = GlashSheetUi.dp(context, 12f)
            }
            addView(segBypass)
            addView(segOnly)
        }
    }

    private fun filterAndSort(
        apps: List<AppBypassEntry>,
        query: String,
        showSystem: Boolean,
        selectedSnapshot: Set<String>,
    ): List<AppBypassEntry> = apps.filter { entry ->
        (showSystem || !entry.isSystem || selectedSnapshot.contains(entry.packageName)) &&
            (query.isEmpty() || entry.labelLower.contains(query) || entry.packageLower.contains(query))
    }.sortedWith(
        compareByDescending<AppBypassEntry> { selectedSnapshot.contains(it.packageName) }
            .thenBy { it.labelLower },
    )

    private suspend fun loadInstalledApps(appContext: Context): List<AppBypassEntry> {
        val pm = appContext.packageManager
        val selfPkg = appContext.packageName
        val installed = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            pm.getInstalledApplications(PackageManager.ApplicationInfoFlags.of(0L))
        } else {
            @Suppress("DEPRECATION")
            pm.getInstalledApplications(0)
        }
        val result = ArrayList<AppBypassEntry>(installed.size)
        for (info in installed) {
            currentCoroutineContext().ensureActive()
            if (info.packageName == selfPkg) continue
            val isSys = (info.flags and ApplicationInfo.FLAG_SYSTEM) != 0 &&
                (info.flags and ApplicationInfo.FLAG_UPDATED_SYSTEM_APP) == 0
            val label = runCatching { pm.getApplicationLabel(info).toString() }.getOrDefault(info.packageName)
            result.add(
                AppBypassEntry(
                    label = label,
                    packageName = info.packageName,
                    labelLower = label.lowercase(Locale.ROOT),
                    packageLower = info.packageName.lowercase(Locale.ROOT),
                    isSystem = isSys,
                ),
            )
        }
        return result
    }
}
