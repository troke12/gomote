package dev.ocy.gomote.data

import dev.ocy.gomote.model.SessionInfo
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody

/**
 * REST client for a single GoMote agent.
 * Base URL: http://<magicdns-host>:8090
 */
class AgentApi(private val device: Device, private val bearerToken: String) {
    private val http = OkHttpClient()
    private val json = Json { ignoreUnknownKeys = true }

    private fun get(path: String): String {
        val request = Request.Builder()
            .url("http://${device.host}:${device.port}$path")
            .header("Authorization", "Bearer $bearerToken")
            .build()
        http.newCall(request).execute().use { resp ->
            return resp.body?.string().orEmpty()
        }
    }

    /** GET /api/sessions */
    fun listSessions(): List<SessionInfo> =
        json.decodeFromString(get("/api/sessions"))

    /** POST /api/sessions {cwd, profile} */
    fun createSession(cwd: String, profile: String): SessionInfo {
        val body = """{"cwd":"$cwd","profile":"$profile"}"""
            .toRequestBody("application/json".toMediaTypeOrNull())
        val request = Request.Builder()
            .url("http://${device.host}:${device.port}/api/sessions")
            .header("Authorization", "Bearer $bearerToken")
            .post(body)
            .build()
        http.newCall(request).execute().use { resp ->
            return json.decodeFromString(resp.body?.string().orEmpty())
        }
    }
}
