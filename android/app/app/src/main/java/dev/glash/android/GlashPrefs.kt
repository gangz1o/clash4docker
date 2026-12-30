package dev.glash.android

import android.content.Context
import android.content.SharedPreferences
import android.os.Bundle
import androidx.core.content.edit

/**
 * UI-process preference store (`glash_android_prefs.xml`).
 *
 * IMPORTANT: Only the UI process writes to this SharedPreferences file.
 * The `:vpn` process maintains its own atomic `vpn_prefs_snapshot.json` via [VpnPrefsStore]
 * and only ever performs a one-time read-only fallback if that snapshot file does not exist yet.
 */
class GlashPrefs(context: Context) {
    private val sp: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    var splitMode: String
        get() = sp.getString(KEY_SPLIT_MODE, SPLIT_MODE_BYPASS) ?: SPLIT_MODE_BYPASS
        set(value) = sp.edit { putString(KEY_SPLIT_MODE, value) }

    var selectedPackages: Set<String>
        get() = sp.getStringSet(KEY_SELECTED_PACKAGES, emptySet())?.toSet() ?: emptySet()
        set(value) = sp.edit { putStringSet(KEY_SELECTED_PACKAGES, value.toSet()) }

    val selectedPackageCount: Int
        get() = sp.getStringSet(KEY_SELECTED_PACKAGES, emptySet())?.size ?: 0

    var enableIPv6: Boolean
        get() = sp.getBoolean(KEY_ENABLE_IPV6, false)
        set(value) = sp.edit { putBoolean(KEY_ENABLE_IPV6, value) }

    var bypassLan: Boolean
        get() = sp.getBoolean(KEY_BYPASS_LAN, true)
        set(value) = sp.edit { putBoolean(KEY_BYPASS_LAN, value) }

    var mtu: Int
        get() = sp.getInt(KEY_MTU, DEFAULT_MTU).coerceIn(1280, 9000)
        set(value) = sp.edit { putInt(KEY_MTU, value.coerceIn(1280, 9000)) }

    /** Batched single-commit write for App Bypass settings (avoids split async apply writes). */
    fun saveSplitConfig(mode: String, packages: Set<String>) {
        sp.edit {
            putString(KEY_SPLIT_MODE, mode)
            putStringSet(KEY_SELECTED_PACKAGES, packages.toSet())
        }
    }

    /** Batched single-commit write for tunnel settings (avoids split async apply writes). */
    fun saveTunnelSettings(bypassLan: Boolean, enableIPv6: Boolean) {
        sp.edit {
            putBoolean(KEY_BYPASS_LAN, bypassLan)
            putBoolean(KEY_ENABLE_IPV6, enableIPv6)
        }
    }

    fun toBundle(): Bundle = Bundle().apply {
        putString(KEY_SPLIT_MODE, splitMode)
        putStringArrayList(KEY_SELECTED_PACKAGES, ArrayList(selectedPackages))
        putBoolean(KEY_ENABLE_IPV6, enableIPv6)
        putBoolean(KEY_BYPASS_LAN, bypassLan)
        putInt(KEY_MTU, mtu)
    }

    companion object {
        private const val PREFS_NAME = "glash_android_prefs"
        internal const val KEY_SPLIT_MODE = "split_mode"
        internal const val KEY_SELECTED_PACKAGES = "selected_packages"
        internal const val KEY_ENABLE_IPV6 = "enable_ipv6"
        internal const val KEY_BYPASS_LAN = "bypass_lan"
        internal const val KEY_MTU = "mtu"

        const val SPLIT_MODE_BYPASS = "bypass"
        const val SPLIT_MODE_ONLY = "only"
        const val DEFAULT_MTU = 1500
        const val DEFAULT_DNS_LISTEN = "127.0.0.1:1053"
        const val DEFAULT_LISTEN_PORT = 19095
        const val DEFAULT_LISTEN_ADDR = "127.0.0.1:19095"
    }
}
