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
    val state: String = "running",
    @SerialName("last_output_at") val lastOutputAt: String = "",
    @SerialName("last_event") val lastEvent: String = "",
    @SerialName("last_body") val lastBody: String = "",
    @SerialName("waiting_since") val waitingSince: String = "",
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
    @SerialName("pty_id") val ptyId: String = "",
    val state: String = "idle",
    @SerialName("last_output_at") val lastOutputAt: String = "",
    @SerialName("last_event") val lastEvent: String = "",
    @SerialName("last_body") val lastBody: String = "",
    @SerialName("waiting_since") val waitingSince: String = "",
)

/** GET /api/inbox — one live session that may need the user. */
@Serializable
data class InboxItem(
    @SerialName("pty_id") val ptyId: String,
    @SerialName("claude_id") val claudeId: String = "",
    val cwd: String = "",
    val title: String = "",
    val status: String = "running",
    val state: String = "idle",
    @SerialName("last_output_at") val lastOutputAt: String = "",
    @SerialName("last_event") val lastEvent: String = "",
    @SerialName("last_body") val lastBody: String = "",
    @SerialName("waiting_since") val waitingSince: String = "",
)

/** POST /api/ws-ticket */
@Serializable
data class WsTicket(
    val ticket: String,
    @SerialName("expires_in_seconds") val expiresInSeconds: Int = 30,
)

/** GET /ws/events — one device-level notification event. */
@Serializable
data class AgentEvent(
    val seq: Long = 0,
    val id: String = "",
    val kind: String = "",
    val device: String = "",
    @SerialName("claude_id") val claudeId: String = "",
    @SerialName("pty_id") val ptyId: String = "",
    val cwd: String = "",
    val title: String = "",
    val body: String = "",
    val tool: String = "",
    val command: String = "",
    val ref: String = "",
    @SerialName("files_changed") val filesChanged: Int = 0,
    val insertions: Int = 0,
    val deletions: Int = 0,
    @SerialName("diff_stat") val diffStat: String = "",
    @SerialName("created_at") val createdAt: String = "",
)
