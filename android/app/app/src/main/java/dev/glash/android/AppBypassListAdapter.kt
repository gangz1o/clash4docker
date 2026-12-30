package dev.glash.android

import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.drawable.Drawable
import android.text.TextUtils
import android.util.LruCache
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.widget.AbsListView
import android.widget.BaseAdapter
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import com.google.android.material.materialswitch.MaterialSwitch
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal data class AppBypassEntry(
    val label: String,
    val packageName: String,
    val labelLower: String,
    val packageLower: String,
    val isSystem: Boolean,
)

internal class AppBypassListAdapter(
    private val context: Context,
    private val sheetScope: CoroutineScope,
    private val palette: GlashSheetPalette,
    private val selected: MutableSet<String>,
    private val onSelectionChanged: () -> Unit,
) : BaseAdapter() {

    private val pm: PackageManager = context.applicationContext.packageManager
    private val iconSize = GlashSheetUi.dp(context, 40f).coerceAtLeast(1)
    private val placeholderIcon: Drawable = GlashSheetUi.roundRect(context, palette.well, 10f)
    private var items: List<AppBypassEntry> = emptyList()

    private class ViewHolder(
        val iconView: ImageView,
        val titleView: TextView,
        val pkgView: TextView,
        val toggleSwitch: MaterialSwitch,
    ) {
        var boundPackage: String? = null
        var iconJob: Job? = null
    }

    fun submitList(newItems: List<AppBypassEntry>) {
        items = newItems
        notifyDataSetChanged()
    }

    override fun getCount(): Int = items.size
    override fun getItem(position: Int): AppBypassEntry = items[position]
    override fun getItemId(position: Int): Long = position.toLong()

    override fun getView(position: Int, convertView: View?, parent: ViewGroup): View {
        val row: LinearLayout
        val holder: ViewHolder
        if (convertView is LinearLayout && convertView.tag is ViewHolder) {
            row = convertView
            holder = convertView.tag as ViewHolder
        } else {
            val hPad = GlashSheetUi.dp(context, 6f)
            val vPad = GlashSheetUi.dp(context, 9f)
            val iconView = ImageView(context).apply {
                scaleType = ImageView.ScaleType.FIT_CENTER
                layoutParams = LinearLayout.LayoutParams(iconSize, iconSize)
            }
            val titleView = TextView(context).apply {
                textSize = 14f
                typeface = GlashSheetUi.MEDIUM_TYPEFACE
                setTextColor(palette.ink)
                isSingleLine = true
                ellipsize = TextUtils.TruncateAt.END
            }
            val pkgView = TextView(context).apply {
                textSize = 11.5f
                setTextColor(palette.inkMuted)
                isSingleLine = true
                ellipsize = TextUtils.TruncateAt.END
            }
            val textCol = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = GlashSheetUi.dp(context, 12f)
                    marginEnd = GlashSheetUi.dp(context, 10f)
                }
                addView(titleView)
                addView(pkgView)
            }
            val toggleSwitch = GlashSheetUi.styledSwitch(context, checked = false, enabled = true, palette = palette)
            holder = ViewHolder(iconView, titleView, pkgView, toggleSwitch)
            row = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                descendantFocusability = ViewGroup.FOCUS_BLOCK_DESCENDANTS
                setPadding(hPad, vPad, hPad, vPad)
                background = GlashSheetUi.rippleRect(context, Color.TRANSPARENT, palette.ripple, 12f)
                layoutParams = AbsListView.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                )
                addView(iconView)
                addView(textCol)
                addView(toggleSwitch)
                tag = holder
                setOnClickListener { view ->
                    val pkg = holder.boundPackage ?: return@setOnClickListener
                    val nextChecked = !selected.contains(pkg)
                    if (nextChecked) selected.add(pkg) else selected.remove(pkg)
                    holder.toggleSwitch.isChecked = nextChecked
                    view.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    onSelectionChanged()
                }
            }
        }

        val entry = items[position]
        holder.boundPackage = entry.packageName
        holder.titleView.text = entry.label
        holder.pkgView.text = entry.packageName
        holder.toggleSwitch.isChecked = selected.contains(entry.packageName)
        holder.toggleSwitch.jumpDrawablesToCurrentState()

        bindIconAsync(holder, entry.packageName)
        return row
    }

    private fun bindIconAsync(holder: ViewHolder, packageName: String) {
        holder.iconJob?.cancel()
        holder.iconJob = null
        holder.iconView.tag = packageName

        val cached = iconCache.get(packageName)
        if (cached != null && !cached.isRecycled) {
            holder.iconView.setImageBitmap(cached)
            return
        }

        holder.iconView.setImageDrawable(placeholderIcon)
        val targetSize = iconSize
        holder.iconJob = sheetScope.launch {
            val loaded = withContext(iconLoadDispatcher) {
                currentCoroutineContext().ensureActive()
                val drawable = runCatching { pm.getApplicationIcon(packageName) }.getOrNull()
                    ?: return@withContext null
                currentCoroutineContext().ensureActive()
                runCatching { rasterizeDrawable(drawable, targetSize) }.getOrNull()
            } ?: return@launch
            iconCache.put(packageName, loaded)
            if (holder.iconView.tag == packageName) {
                holder.iconView.setImageBitmap(loaded)
            }
        }
    }

    private fun rasterizeDrawable(drawable: Drawable, sizePx: Int): Bitmap {
        val bitmap = Bitmap.createBitmap(sizePx, sizePx, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        drawable.setBounds(0, 0, sizePx, sizePx)
        drawable.draw(canvas)
        return bitmap
    }

    companion object {
        // Bound concurrent Binder PM icon loads + bitmap decodes during fast flings.
        private val iconLoadDispatcher = Dispatchers.IO.limitedParallelism(3)

        // 6 MiB icon bitmap cache (sized in KiB; ~60-106 icons on xxhdpi/xxxhdpi, cleared on dismiss/trim).
        private const val ICON_CACHE_MAX_KB = 6144
        private val iconCache = object : LruCache<String, Bitmap>(ICON_CACHE_MAX_KB) {
            override fun sizeOf(key: String, value: Bitmap): Int {
                return (value.allocationByteCount / 1024).coerceAtLeast(1)
            }
        }

        fun clearIconCache() {
            iconCache.evictAll()
        }
    }
}
