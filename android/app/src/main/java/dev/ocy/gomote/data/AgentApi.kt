package dev.ocy.gomote.data

import dev.ocy.gomote.model.AgentInfo
import dev.ocy.gomote.model.ClaudeSession
import dev.ocy.gomote.model.InboxItem
import dev.ocy.gomote.model.Project
import dev.ocy.gomote.model.SessionInfo
import dev.ocy.gomote.model.WsTicket
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

/**
 * Blocking REST client for one GoMote agent.
 * Call from Dispatchers.IO (see ui layer).
 */
class AgentApi(private val device: Device, private val bearerToken: String) {

    private val http = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .build()

    private val json = Json { ignoreUnknownKeys = true }

    private fun url(path: String, query: Map<String, String> = emptyMap()) =
        "http://${device.host}:${device.port}$path".toHttpUrl().newBuilder()
            .apply { query.forEach { (k, v) -> addQueryParameter(k, v) } }
            .build()

    private fun newRequest(
        path: String,
        method: String = "GET",
        body: RequestBody? = null,
        query: Map<String, String> = emptyMap(),
    ): Request = Request.Builder()
        .url(url(path, query))
        .header("Authorization", "Bearer $bearerToken")
        .method(method, body)
        .build()

    private fun exec(request: Request): String =
        http.newCall(request).execute().use { resp ->
            if (!resp.isSuccessful) throw ApiException(resp.code, resp.body?.string().orEmpty())
            resp.body?.string().orEmpty()
        }

    fun info(): AgentInfo = json.decodeFromString(exec(newRequest("/api/info")))

    fun listSessions(): List<SessionInfo> =
        json.decodeFromString(exec(newRequest("/api/sessions")))

    fun projects(): List<Project> =
        json.decodeFromString(exec(newRequest("/api/projects")))

    fun projectSessions(projectPath: String): List<ClaudeSession> =
        json.decodeFromString(
            exec(newRequest("/api/projects/sessions", query = mapOf("path" to projectPath))),
        )

    /** Live sessions of this agent, most urgent first. */
    fun inbox(): List<InboxItem> =
        json.decodeFromString(exec(newRequest("/api/inbox")))

    /** Opens (or re-attaches) a saved Claude session; returns its PTY. */
    fun resumeSession(claudeId: String, cwd: String): SessionInfo {
        val payload = buildJsonObject {
            put("claude_id", claudeId)
            put("cwd", cwd)
        }.toString().toRequestBody(JSON)
        return json.decodeFromString(
            exec(newRequest("/api/sessions/resume", "POST", payload)),
        )
    }

    fun createSession(cwd: String, profile: String): SessionInfo {
        val payload = buildJsonObject {
            put("cwd", cwd)
            put("profile", profile)
        }.toString().toRequestBody(JSON)
        return json.decodeFromString(exec(newRequest("/api/sessions", "POST", payload)))
    }

    fun deleteSession(id: String) {
        exec(newRequest("/api/sessions/$id", "DELETE"))
    }

    fun aliasSession(claudeId: String, alias: String) {
        val payload = buildJsonObject {
            put("claude_id", claudeId)
            put("alias", alias)
        }.toString().toRequestBody(JSON)
        exec(newRequest("/api/projects/sessions/alias", "POST", payload))
    }

    fun archiveSession(claudeId: String, confirm: String) {
        val payload = buildJsonObject {
            put("claude_id", claudeId)
            put("confirm", confirm)
        }.toString().toRequestBody(JSON)
        exec(newRequest("/api/projects/sessions/archive", "POST", payload))
    }

    fun search(query: String): String =
        exec(newRequest("/api/search", query = mapOf("q" to query)))

    fun sessionDiff(ptyId: String): String =
        exec(newRequest("/api/sessions/$ptyId/diff"))

    fun uploadImage(ptyId: String, bytes: ByteArray, filename: String, mime: String): String {
        val body = okhttp3.MultipartBody.Builder().setType(okhttp3.MultipartBody.FORM)
            .addFormDataPart("file", filename, bytes.toRequestBody(mime.toMediaType()))
            .build()
        return exec(newRequest("/api/sessions/$ptyId/upload", "POST", body))
    }

    /** Answers a permission event. Throws ApiException(409) when stale. */
    fun approve(ptyId: String, eventId: String, allow: Boolean) {
        val payload = buildJsonObject {
            put("event_id", eventId)
            put("decision", if (allow) "allow" else "deny")
        }.toString().toRequestBody(JSON)
        exec(newRequest("/api/sessions/$ptyId/approve", "POST", payload))
    }

    /** Writes a reply into the session and submits it. */
    fun sendInput(ptyId: String, text: String, eventId: String? = null) {
        val payload = buildJsonObject {
            put("text", text)
            put("submit", true)
            if (eventId != null) put("event_id", eventId)
        }.toString().toRequestBody(JSON)
        exec(newRequest("/api/sessions/$ptyId/input", "POST", payload))
    }

    /** Device-level event stream: replay after `since`, then live. */
    fun eventsRequest(since: Long): Request =
        newRequest("/ws/events", query = mapOf("since" to since.toString()))

    /** Single-use ticket for the WebView WebSocket handshake. */
    fun wsTicket(): String {
        val body = "".toRequestBody(JSON)
        val raw = exec(newRequest("/api/ws-ticket", "POST", body))
        return json.decodeFromString<WsTicket>(raw).ticket
    }

    companion object {
        private val JSON = "application/json".toMediaType()
    }
}

/** Non-2xx response. `code` lets callers treat 409 (stale prompt) specially. */
class ApiException(val code: Int, message: String) : IOException("HTTP $code $message")
