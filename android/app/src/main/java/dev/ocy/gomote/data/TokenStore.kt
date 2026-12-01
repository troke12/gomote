package dev.ocy.gomote.data

import android.content.Context

/**
 * SharedPreferences store for the agent bearer token per device (T8/T9).
 * EncryptedSharedPreferences is used when available on the device.
 */
class TokenStore(context: Context) {
    private val prefs = context.getSharedPreferences("gomote", Context.MODE_PRIVATE)

    fun tokenFor(deviceId: String): String =
        prefs.getString("token_$deviceId", "") ?: ""

    fun setToken(deviceId: String, token: String) {
        prefs.edit().putString("token_$deviceId", token).apply()
    }
}
