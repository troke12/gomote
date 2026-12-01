package dev.ocy.gomote.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** GET /api/info */
@Serializable
data class AgentInfo(
    @SerialName("device_name") val deviceName: String,
    val version: String,
    @SerialName("server_time") val serverTime: String = "",
)

/** A PTY owned by the agent (GET /api/sessions). */
@Serializable
data class SessionInfo(
    val id: String,
    val cwd: String = "",
    val profile: String = "",
    val status: String = "running",
    val pid: Int = 0,
    @SerialName("claude_id") val claudeId: String = "",
)

/** GET /api/projects — a folder with Claude Code history. */
@Serializable
data class Project(
    val path: String,
    val name: String,
    @SerialName("session_count") val sessionCount: Int = 0,
    @SerialName("last_active") val lastActive: String = "",
)

/** GET /api/projects/sessions — one saved Claude session. */
@Serializable
data class ClaudeSession(
    val id: String,
    val project: String = "",
    val title: String = "",
    val modified: String = "",
    val size: Long = 0,
    val running: Boolean = false,
)

/** POST /api/ws-ticket */
@Serializable
data class WsTicket(
    val ticket: String,
    @SerialName("expires_in_seconds") val expiresInSeconds: Int = 30,
)
