package dev.ocy.gomote.data

import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.WebSocket
import okhttp3.WebSocketListener

/**
 * WebSocket client for one session: ws://<host>:8090/ws/sessions/<id>
 *
 * - server output frames → onOutput callback (UI)
 * - sendInput → agent writes to the PTY
 */
class WsClient(
    private val host: String,
    private val sessionId: String,
    private val onOutput: (String) -> Unit,
) {
    private val http = OkHttpClient()
    private var socket: WebSocket? = null

    init {
        val request = Request.Builder()
            .url("ws://$host:8090/ws/sessions/$sessionId")
            .build()
        socket = http.newWebSocket(request, object : WebSocketListener() {
            override fun onMessage(ws: WebSocket, text: String) = onOutput(text)
        })
    }

    fun sendInput(text: String) {
        socket?.send(text)
    }

    fun close() {
        socket?.close(1000, null)
    }
}
