package dev.ocy.gomote.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** GET /api/info */
@Serializable
data class AgentInfo(
    @SerialName("device_name") val deviceName: String,
    val version: String,
)

/** GET /api/sessions → [...] */
@Serializable
data class SessionInfo(
    val id: String,
    val cwd: String,
    val profile: String,
    val status: String,
)

/** Frame WebSocket: arah server → client (output PTY). */
@Serializable
data class OutputFrame(
    val data: String, // UTF-8 output, ANSI sudah di-strip agent
)
