package dev.ocy.gomote.ui

import android.annotation.SuppressLint
import android.net.Uri
import android.webkit.JavascriptInterface
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.notify.Notifier
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Live TUI: xterm.js in a WebView, bridged to the agent's PTY over a
 * WebSocket authenticated with a single-use ticket.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun TerminalScreen(deviceId: String, sessionId: String) {
    val context = LocalContext.current
    var pageUrl by remember(deviceId, sessionId) { mutableStateOf<String?>(null) }
    var error by remember(deviceId, sessionId) { mutableStateOf<String?>(null) }

    LaunchedEffect(deviceId, sessionId) {
        Notifier.ensureChannel(context)
        withContext(Dispatchers.IO) {
            runCatching {
                val repo = DeviceRepository(context)
                val device = repo.find(deviceId) ?: error("device not found")
                val ticket = DeviceRepository.api(context, deviceId).wsTicket()
                buildString {
                    append("file:///android_asset/xterm.html")
                    append("?host=").append(Uri.encode(device.host))
                    append("&port=").append(device.port)
                    append("&session=").append(Uri.encode(sessionId))
                    append("&ticket=").append(Uri.encode(ticket))
                }
            }
        }.onSuccess { pageUrl = it }
            .onFailure { error = it.message ?: "could not open the session" }
    }

    Surface {
        val url = pageUrl
        if (url == null) {
            Box(modifier = Modifier.fillMaxSize().padding(24.dp)) {
                Text(
                    error ?: "Connecting…",
                    color = if (error != null) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
                )
            }
            return@Surface
        }

        var webView by remember { mutableStateOf<WebView?>(null) }
        DisposableEffect(Unit) {
            onDispose {
                webView?.destroy()
                webView = null
            }
        }

        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { ctx ->
                WebView(ctx).apply {
                    settings.javaScriptEnabled = true
                    settings.domStorageEnabled = true
                    settings.allowFileAccess = true
                    settings.mixedContentMode = WebSettings.MIXED_CONTENT_ALWAYS_ALLOW
                    webViewClient = WebViewClient()
                    addJavascriptInterface(
                        TerminalBridge {
                            Notifier.notifyDone(context, "GoMote", "Claude finished responding")
                        },
                        "GoMote",
                    )
                    loadUrl(url)
                    webView = this
                }
            },
        )
    }
}

/** Exposed to xterm.html as `window.GoMote`. */
private class TerminalBridge(private val onIdle: () -> Unit) {
    @JavascriptInterface
    fun onIdle() = onIdle()
}
