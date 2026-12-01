package dev.ocy.gomote.data

import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener

/**
 * WebSocket client ke agent: ws://<tailscale-host>:8090/ws/sessions/<id>
 *
 * - output PTY → onMessage → UI terminal
 * - input user → send(String)
 */
class WsClient(
    private val host: String,
    private val bearerToken: String,
    private val onOutput: (String) -> Unit,
) {
    private val http = OkHttpClient()
    private var socket: WebSocket? = null

    fun connect(sessionId: String) {
        val request = Request.Builder()
            .url("ws://$host:8090/ws/sessions/$sessionId")
            .header("Authorization", "Bearer $bearerToken")
            .build()
        socket = http.newWebSocket(request, object : WebSocketListener() {
            override fun onMessage(ws: WebSocket, text: String) = onOutput(text)
            // TODO: onOpen → subscribe, onFailure → reconnect w/ backoff
        })
    }

    fun sendInput(text: String) {
        socket?.send(text)
    }

    fun close() = socket?.close(1000, null)
}
