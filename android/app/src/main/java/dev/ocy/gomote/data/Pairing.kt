package dev.ocy.gomote.data

import android.content.Context
import android.net.Uri
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

/**
 * QR / link pairing (`gomote-agent pair`). The link carries a single-use
 * code, not the bearer token; the code is traded at POST /api/pair.
 */
object Pairing {

    data class Link(val host: String, val port: Int, val code: String)

    private val json = Json { ignoreUnknownKeys = true }

    /** Parses `gomote://pair?host=…&port=…&code=…`. */
    fun parse(raw: String): Link {
        val uri = Uri.parse(raw.trim())
        require(uri.scheme == "gomote" && uri.host == "pair") { "That is not a GoMote pairing link." }
        val host = uri.getQueryParameter("host")?.trim().orEmpty()
        val code = uri.getQueryParameter("code")?.trim().orEmpty()
        val port = uri.getQueryParameter("port")?.toIntOrNull() ?: 8090
        require(host.isNotEmpty()) { "Pairing link has no host." }
        require(code.isNotEmpty()) { "Pairing link has no code." }
        return Link(host, port, code)
    }

    /**
     * Exchanges the code for a bearer token and stores the device.
     * Returns the device id. Throws IOException with a user-facing message.
     */
    fun redeem(context: Context, link: String): String {
        val target = parse(link)
        val payload = buildJsonObject { put("code", target.code) }
            .toString()
            .toRequestBody("application/json".toMediaType())

        val client = OkHttpClient.Builder()
            .connectTimeout(6, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .build()
        val request = Request.Builder()
            .url("http://${target.host}:${target.port}/api/pair")
            .post(payload)
            .build()

        val result = client.newCall(request).execute().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw IOException(
                    when (resp.code) {
                        401 -> "Code expired or already used. Run `gomote-agent pair` again."
                        429 -> "Too many attempts. Wait a minute and try again."
                        else -> "Agent returned HTTP ${resp.code}."
                    },
                )
            }
            json.decodeFromString<PairResult>(body)
        }

        val repo = DeviceRepository(context)
        val existing = repo.devices().firstOrNull {
            it.host == target.host && it.port == target.port
        }
        val device = Device(
            id = existing?.id ?: freeId(repo, slug(result.deviceName, target)),
            displayName = result.deviceName.ifBlank { target.host },
            host = target.host,
            port = target.port,
        )
        repo.upsert(device, result.token)
        return device.id
    }

    private fun slug(name: String, target: Link): String {
        val base = name.lowercase().replace(Regex("[^a-z0-9]+"), "-").trim('-')
        return base.ifEmpty { target.host.replace('.', '-') }
    }

    private fun freeId(repo: DeviceRepository, base: String): String {
        val taken = repo.devices().map { it.id }.toSet()
        if (base !in taken) return base
        var n = 2
        while ("$base-$n" in taken) n++
        return "$base-$n"
    }

    @Serializable
    private data class PairResult(
        @SerialName("device_name") val deviceName: String = "",
        val token: String = "",
        val version: String = "",
    )
}
