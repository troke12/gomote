package dev.ocy.gomote.data

import dev.ocy.gomote.model.AgentInfo
import dev.ocy.gomote.model.SessionInfo
import kotlinx.serialization.json.Json

/**
 * REST client untuk GoMote agent di satu host tailscale.
 *
 * Base URL contoh: http://laptop.tailnet-xyz.ts.net:8090
 * (MagicDNS) — IP tailscale statis juga oke.
 */
class AgentApi(
    private val baseUrl: String,
    private val bearerToken: String,
) {
    private val json = Json { ignoreUnknownKeys = true }

    // TODO: OkHttpClient + interceptor Authorization: Bearer <token>
    //   + konverter kotlinx.serialization.

    suspend fun info(): AgentInfo = TODO("fase 2")
    suspend fun listSessions(): List<SessionInfo> = TODO("fase 2")
    suspend fun createSession(cwd: String, profile: String): SessionInfo = TODO("fase 2")
    suspend fun deleteSession(id: String) = TODO("fase 2")
}
