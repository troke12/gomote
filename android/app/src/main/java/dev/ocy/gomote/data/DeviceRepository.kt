package dev.ocy.gomote.data

import android.content.Context
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

/**
 * Device + token persistence. Devices are stored as JSON in the
 * encrypted prefs; tokens live under a separate key per device id.
 */
class DeviceRepository(context: Context) {

    private val prefs = SettingsStore(context).prefs
    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    fun devices(): List<Device> {
        val raw = prefs.getString(KEY_DEVICES, null) ?: return emptyList()
        return runCatching {
            json.decodeFromString<List<Device>>(raw)
        }.getOrDefault(emptyList())
    }

    fun find(id: String): Device? = devices().firstOrNull { it.id == id }

    /** Adds or replaces a device. Pass a non-null token to update it. */
    fun upsert(device: Device, token: String? = null) {
        val list = devices().filterNot { it.id == device.id } + device
        val editor = prefs.edit().putString(KEY_DEVICES, json.encodeToString(list))
        if (token != null) editor.putString(tokenKey(device.id), token)
        editor.apply()
    }

    fun delete(id: String) {
        val list = devices().filterNot { it.id == id }
        prefs.edit()
            .putString(KEY_DEVICES, json.encodeToString(list))
            .remove(tokenKey(id))
            .apply()
    }

    fun token(deviceId: String): String = prefs.getString(tokenKey(deviceId), "") ?: ""

    /** Global switch for the background notification service. */
    fun backgroundNotifications(): Boolean = prefs.getBoolean(KEY_BACKGROUND, false)

    fun setBackgroundNotifications(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_BACKGROUND, enabled).apply()
    }

    companion object {
        private const val KEY_DEVICES = "devices"
        private const val KEY_BACKGROUND = "background_notifications"
        private fun tokenKey(id: String) = "token_$id"

        /** Builds a REST client for a saved device, or null if unknown. */
        fun api(context: Context, deviceId: String): AgentApi {
            val repo = DeviceRepository(context)
            val device = repo.find(deviceId) ?: error("unknown device: $deviceId")
            return AgentApi(device, repo.token(deviceId))
        }
    }
}
