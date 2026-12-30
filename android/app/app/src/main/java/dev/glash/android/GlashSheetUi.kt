package dev.glash.android

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import androidx.annotation.StringRes
import androidx.core.graphics.ColorUtils
import androidx.core.graphics.toColorInt
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import com.google.android.material.bottomsheet.BottomSheetBehavior
import com.google.android.material.bottomsheet.BottomSheetDialog
import com.google.android.material.materialswitch.MaterialSwitch
import com.google.android.material.shape.CornerFamily
import com.google.android.material.shape.MaterialShapeDrawable
import com.google.android.material.shape.ShapeAppearanceModel

internal data class GlashSheetPalette(
    val isDark: Boolean,
    val surface: Int,
    val well: Int,
    val track: Int,
    val card: Int,
    val thumb: Int,
    val ink: Int,
    val inkMuted: Int,
    val border: Int,
    val accent: Int,
    val accentInk: Int,
    val accentWash: Int,
    val accentText: Int,
    val logBg: Int,
    val logInk: Int,
    val ripple: Int,
) {
    companion object {
        fun of(isDark: Boolean): GlashSheetPalette = if (isDark) {
            GlashSheetPalette(
                isDark = true, surface = "#11151F".toColorInt(), well = "#1A2030".toColorInt(),
                track = "#171C29".toColorInt(), card = "#161B28".toColorInt(), thumb = "#222A3D".toColorInt(),
                ink = "#F1F5F9".toColorInt(), inkMuted = "#94A3B8".toColorInt(), border = "#242D40".toColorInt(),
                accent = "#34D399".toColorInt(), accentInk = "#062016".toColorInt(), accentWash = "#123127".toColorInt(),
                accentText = "#34D399".toColorInt(), logBg = "#080B12".toColorInt(), logInk = "#CBD5E1".toColorInt(),
                ripple = ColorUtils.setAlphaComponent("#FFFFFF".toColorInt(), 28),
            )
        } else {
            GlashSheetPalette(
                isDark = false, surface = "#FFFFFF".toColorInt(), well = "#ECF0F6".toColorInt(),
                track = "#ECF0F6".toColorInt(), card = "#F5F7FA".toColorInt(), thumb = "#FFFFFF".toColorInt(),
                ink = "#0F172A".toColorInt(), inkMuted = "#64748B".toColorInt(), border = "#E2E8F0".toColorInt(),
                accent = "#0E8A58".toColorInt(), accentInk = "#FFFFFF".toColorInt(), accentWash = "#E6F5EE".toColorInt(),
                accentText = "#0A6E45".toColorInt(), logBg = "#0F172A".toColorInt(), logInk = "#E2E8F0".toColorInt(),
                ripple = ColorUtils.setAlphaComponent("#0F172A".toColorInt(), 22),
            )
        }
    }
}

internal object GlashSheetUi {

    val MEDIUM_TYPEFACE: Typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)

    fun dp(context: Context, value: Float): Int =
        (value * context.resources.displayMetrics.density + 0.5f).toInt()

    fun roundRect(
        context: Context,
        fillColor: Int,
        radiusDp: Float,
        strokeColor: Int = Color.TRANSPARENT,
        strokeDp: Float = 0f,
    ): GradientDrawable = GradientDrawable().apply {
        shape = GradientDrawable.RECTANGLE
        cornerRadius = radiusDp * context.resources.displayMetrics.density
        setColor(fillColor)
        if (strokeColor != Color.TRANSPARENT && strokeDp > 0f) {
            setStroke(dp(context, strokeDp).coerceAtLeast(1), strokeColor)
        }
    }

    fun rippleRect(
        context: Context,
        fillColor: Int,
        rippleColor: Int,
        radiusDp: Float,
        strokeColor: Int = Color.TRANSPARENT,
        strokeDp: Float = 0f,
    ): Drawable = RippleDrawable(
        ColorStateList.valueOf(rippleColor),
        roundRect(context, fillColor, radiusDp, strokeColor, strokeDp),
        roundRect(context, Color.WHITE, radiusDp),
    )

    private fun topRoundedSurface(context: Context, palette: GlashSheetPalette): MaterialShapeDrawable {
        val r = 28f * context.resources.displayMetrics.density
        val shape = ShapeAppearanceModel.builder()
            .setTopLeftCorner(CornerFamily.ROUNDED, r)
            .setTopRightCorner(CornerFamily.ROUNDED, r)
            .setBottomLeftCorner(CornerFamily.ROUNDED, 0f)
            .setBottomRightCorner(CornerFamily.ROUNDED, 0f)
            .build()
        return MaterialShapeDrawable(shape).apply {
            fillColor = ColorStateList.valueOf(palette.surface)
        }
    }

    fun createSheetRoot(context: Context, palette: GlashSheetPalette): LinearLayout {
        val padH = dp(context, 20f)
        val padTop = dp(context, 10f)
        val basePadBottom = dp(context, 18f)

        val root = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = null
            setPadding(padH, padTop, padH, basePadBottom)
        }

        root.addView(View(context).apply {
            background = roundRect(
                context,
                ColorUtils.setAlphaComponent(palette.inkMuted, if (palette.isDark) 96 else 72),
                2f,
            )
            layoutParams = LinearLayout.LayoutParams(dp(context, 36f), dp(context, 4f)).apply {
                gravity = Gravity.CENTER_HORIZONTAL
                bottomMargin = dp(context, 14f)
            }
        })

        // Avoid double nav-bar padding: Material's BottomSheetBehavior already adds navBottom to
        // design_bottom_sheet on edge-to-edge API 35+, so only pad any remaining inset not applied by parent.
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val navBottom = insets.getInsets(WindowInsetsCompat.Type.navigationBars()).bottom
            val parentPadBottom = (v.parent as? View)?.paddingBottom ?: 0
            val extraNavBottom = (navBottom - parentPadBottom).coerceAtLeast(0)
            v.setPadding(padH, padTop, padH, basePadBottom + extraNavBottom)
            insets
        }
        return root
    }

    fun sheetHeader(
        context: Context,
        @StringRes titleRes: Int,
        trailing: View,
        palette: GlashSheetPalette,
    ): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        addView(TextView(context).apply {
            setText(titleRes)
            textSize = 18f
            typeface = MEDIUM_TYPEFACE
            setTextColor(palette.ink)
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        })
        addView(trailing)
    }

    fun buildDialog(context: Context, palette: GlashSheetPalette, content: View): BottomSheetDialog {
        val dialog = BottomSheetDialog(context)
        dialog.setContentView(content)
        val surfaceBg = topRoundedSurface(context, palette)
        val sheet = dialog.findViewById<FrameLayout>(com.google.android.material.R.id.design_bottom_sheet)
        sheet?.background = surfaceBg
        dialog.setOnShowListener {
            if (sheet != null) {
                sheet.background = surfaceBg
                BottomSheetBehavior.from(sheet).apply {
                    state = BottomSheetBehavior.STATE_EXPANDED
                    skipCollapsed = true
                }
                // Re-apply after first onLayoutChild so BottomSheetBehavior cannot swap in default shape/insets.
                sheet.post {
                    if (sheet.background !== surfaceBg) sheet.background = surfaceBg
                    ViewCompat.requestApplyInsets(sheet)
                }
            }
            dialog.window?.let { win ->
                WindowInsetsControllerCompat(win, win.decorView).isAppearanceLightNavigationBars = !palette.isDark
            }
        }
        return dialog
    }

    fun pillButton(
        context: Context,
        @StringRes labelRes: Int,
        palette: GlashSheetPalette,
        primary: Boolean,
        compact: Boolean = false,
        onClick: () -> Unit,
    ): TextView {
        val bg = if (primary) palette.accent else palette.well
        val fg = if (primary) palette.accentInk else palette.ink
        val ripple = if (primary) ColorUtils.setAlphaComponent(palette.accentInk, 38) else palette.ripple
        return TextView(context).apply {
            setText(labelRes)
            setTextColor(fg)
            textSize = if (compact) 12.5f else 14f
            typeface = MEDIUM_TYPEFACE
            gravity = Gravity.CENTER
            isSingleLine = true
            minHeight = dp(context, if (compact) 32f else 44f)
            val hPad = dp(context, if (compact) 13f else 16f)
            val vPad = dp(context, if (compact) 6f else 10f)
            setPadding(hPad, vPad, hPad, vPad)
            background = rippleRect(context, bg, ripple, 999f)
            setOnClickListener {
                it.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                onClick()
            }
        }
    }

    fun statusBadge(
        context: Context,
        @StringRes labelRes: Int,
        active: Boolean,
        palette: GlashSheetPalette,
    ): TextView = TextView(context).apply {
        setText(labelRes)
        textSize = 11.5f
        typeface = MEDIUM_TYPEFACE
        setTextColor(if (active) palette.accentText else palette.inkMuted)
        val hPad = dp(context, 10f)
        val vPad = dp(context, 4f)
        setPadding(hPad, vPad, hPad, vPad)
        background = roundRect(context, if (active) palette.accentWash else palette.well, 999f)
    }

    fun applyChipStyle(context: Context, chip: TextView, selected: Boolean, palette: GlashSheetPalette) {
        chip.setTextColor(if (selected) palette.accentText else palette.inkMuted)
        chip.background = rippleRect(
            context = context,
            fillColor = if (selected) palette.accentWash else palette.track,
            rippleColor = palette.ripple,
            radiusDp = 999f,
            strokeColor = if (selected) ColorUtils.setAlphaComponent(palette.accent, 110) else palette.border,
            strokeDp = 1f,
        )
    }

    fun styledSwitch(
        context: Context,
        checked: Boolean,
        enabled: Boolean,
        palette: GlashSheetPalette,
    ): MaterialSwitch {
        val states = arrayOf(intArrayOf(android.R.attr.state_checked), intArrayOf())
        val trackOff = if (palette.isDark) "#273044".toColorInt() else "#D5DCE6".toColorInt()
        val thumbOff = if (palette.isDark) "#94A3B8".toColorInt() else "#FFFFFF".toColorInt()
        return MaterialSwitch(context).apply {
            isChecked = checked
            isEnabled = enabled
            isClickable = false
            isFocusable = false
            alpha = if (enabled) 1f else 0.45f
            trackTintList = ColorStateList(states, intArrayOf(palette.accent, trackOff))
            thumbTintList = ColorStateList(states, intArrayOf(palette.accentInk, thumbOff))
            trackDecorationTintList = ColorStateList.valueOf(Color.TRANSPARENT)
            minWidth = 0
            minimumWidth = 0
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        }
    }
}
