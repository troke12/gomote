package dev.ocy.gomote.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** GET /api/info */
@Serializable
data class AgentInfo(
    @SerialName("device_name") val deviceName: String,
    val version: String,
    @SerialName("server_time") val serverTime: String,
)

/** GET /api/sessions → [...] */
@Serializable
data class SessionInfo(
    val id: String,
    val cwd: String,
    val profile: String,
    val status: String,
    val pid: Int = 0,
)
