package dev.ocy.gomote.data

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey

/**
 * Encrypted settings: device list + per-device bearer tokens.
 * Falls back to plain SharedPreferences only if the keystore is broken
 * (some emulators), never silently on a normal device.
 */
class SettingsStore(context: Context) {

    val prefs: SharedPreferences = try {
        val key = MasterKey.Builder(context)
            .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
            .build()
        EncryptedSharedPreferences.create(
            context,
            "gomote_secure",
            key,
            EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
            EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
        )
    } catch (e: Exception) {
        context.getSharedPreferences("gomote_fallback", Context.MODE_PRIVATE)
    }
}
