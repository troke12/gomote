package dev.ocy.gomote.data

import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.util.concurrent.TimeUnit

/**
 * WebSocket client for one session: ws://<host>:8090/ws/sessions/<id>
 *
 * - server output frames → onOutput callback (terminal UI)
 * - "GOMOTE_IDLE" control frames → onIdle callback (notification, T11)
 * - sendInput → agent writes into the PTY
 */
class WsClient(
    private val host: String,
    private val sessionId: String,
    private val bearerToken: String = "",
    private val onOutput: (String) -> Unit,
    private val onIdle: () -> Unit = {},
) {
    private val http = OkHttpClient.Builder()
        .pingInterval(30, TimeUnit.SECONDS)
        .build()

    private var socket: WebSocket? = null

    fun connect() {
        val request = Request.Builder()
            .url("ws://$host:8090/ws/sessions/$sessionId")
            .header("Authorization", "Bearer $bearerToken")
            .build()
        socket = http.newWebSocket(request, object : WebSocketListener() {
            override fun onMessage(ws: WebSocket, text: String) {
                if (text.startsWith("GOMOTE_IDLE")) onIdle() else onOutput(text)
            }
        })
    }

    fun sendInput(text: String) {
        socket?.send(text)
    }

    fun close() {
        socket?.close(1000, null)
    }
}
