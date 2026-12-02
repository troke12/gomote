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

    fun unlockForApprovals(): Boolean = prefs.getBoolean(KEY_UNLOCK_APPROVALS, true)

    fun setUnlockForApprovals(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_UNLOCK_APPROVALS, enabled).apply()
    }

    fun terminalFontSize(): Int = prefs.getInt(KEY_FONT_SIZE, 13).let { if (it in listOf(12,13,15)) it else 13 }

    fun setTerminalFontSize(sp: Int) {
        prefs.edit().putInt(KEY_FONT_SIZE, sp).apply()
    }

    fun uploadAutoSend(): Boolean = prefs.getBoolean(KEY_UPLOAD_AUTO_SEND, true)
    fun setUploadAutoSend(enabled: Boolean) = prefs.edit().putBoolean(KEY_UPLOAD_AUTO_SEND, enabled).apply()

    fun quietHoursEnabled(deviceId: String): Boolean = prefs.getBoolean("qh_${deviceId}_enabled", false)
    fun setQuietHoursEnabled(deviceId: String, v: Boolean) = prefs.edit().putBoolean("qh_${deviceId}_enabled", v).apply()
    fun quietHoursStart(deviceId: String): Int = prefs.getInt("qh_${deviceId}_start", 22 * 60)
    fun quietHoursEnd(deviceId: String): Int = prefs.getInt("qh_${deviceId}_end", 7 * 60)
    fun setQuietHours(deviceId: String, startMin: Int, endMin: Int) {
        prefs.edit().putInt("qh_${deviceId}_start", startMin).putInt("qh_${deviceId}_end", endMin).apply()
    }
    fun isQuietHoursActive(deviceId: String, nowMinutes: Int): Boolean {
        if (!quietHoursEnabled(deviceId)) return false
        val start = quietHoursStart(deviceId)
        val end = quietHoursEnd(deviceId)
        return if (start == end) true else if (start < end) nowMinutes in start until end else nowMinutes >= start || nowMinutes < end
    }

    fun deviceEnabled(deviceId: String): Boolean = prefs.getBoolean("enabled_$deviceId", true)
    fun setDeviceEnabled(deviceId: String, enabled: Boolean) = prefs.edit().putBoolean("enabled_$deviceId", enabled).apply()

    fun lastSeen(deviceId: String): Long = prefs.getLong(lastSeenKey(deviceId), 0L)

    fun setLastSeen(deviceId: String, atMs: Long) {
        prefs.edit().putLong(lastSeenKey(deviceId), atMs).apply()
    }

    fun lastEventSeq(deviceId: String): Long = prefs.getLong(seqKey(deviceId), 0L)

    companion object {
        private const val KEY_DEVICES = "devices"
        private const val KEY_BACKGROUND = "background_notifications"
        private const val KEY_UNLOCK_APPROVALS = "unlock_for_approvals"
        private const val KEY_FONT_SIZE = "terminal_font_size"
        private const val KEY_UPLOAD_AUTO_SEND = "upload_auto_send"
        private fun tokenKey(id: String) = "token_$id"
        private fun lastSeenKey(id: String) = "last_seen_$id"
        private fun seqKey(id: String) = "seq_$id"

        /** Builds a REST client for a saved device, or null if unknown. */
        fun api(context: Context, deviceId: String): AgentApi {
            val repo = DeviceRepository(context)
            val device = repo.find(deviceId) ?: error("unknown device: $deviceId")
            return AgentApi(device, repo.token(deviceId))
        }
    }
}
