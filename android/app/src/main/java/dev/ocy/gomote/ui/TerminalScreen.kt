package dev.ocy.gomote.ui

import android.annotation.SuppressLint
import android.net.Uri
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.model.AgentEvent
import dev.ocy.gomote.notify.ActiveSession
import dev.ocy.gomote.notify.AgentEventBus
import dev.ocy.gomote.notify.SessionService
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Live TUI: xterm.js in a WebView, bridged to the agent's PTY over a
 * WebSocket authenticated with a single-use ticket. While this screen is
 * open its session is marked active so the notification service suppresses
 * system notifications for it.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun TerminalScreen(deviceId: String, sessionId: String, onShowDiff: () -> Unit = {}) {
    val context = LocalContext.current
    var pageUrl by remember(deviceId, sessionId) { mutableStateOf<String?>(null) }
    var error by remember(deviceId, sessionId) { mutableStateOf<String?>(null) }
    var banner by remember(deviceId, sessionId) { mutableStateOf<AgentEvent?>(null) }
    var uploadStatus by remember(deviceId, sessionId) { mutableStateOf<String?>(null) }
    var uploading by remember(deviceId, sessionId) { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val pickImage = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri == null || uploading) return@rememberLauncherForActivityResult
        uploading = true
        uploadStatus = "Uploading image…"
        scope.launch {
            val result = withContext(Dispatchers.IO) {
                runCatching {
                    val bytes = context.contentResolver.openInputStream(uri)?.use { it.readBytes() } ?: error("Could not read image")
                    if (bytes.size > 10 * 1024 * 1024) error("Image is over 10 MB")
                    val mime = context.contentResolver.getType(uri) ?: "image/png"
                    val name = "upload-" + System.currentTimeMillis() + when {
                        mime.contains("png") -> ".png"
                        mime.contains("webp") -> ".webp"
                        else -> ".jpg"
                    }
                    val raw = DeviceRepository.api(context, deviceId).uploadImage(sessionId, bytes, name, mime)
                    val path = Regex("\"path\"\\s*:\\s*\"([^\"]+)\"").find(raw)?.groupValues?.get(1) ?: error("Bad upload response")
                    if (DeviceRepository(context).uploadAutoSend()) {
                        DeviceRepository.api(context, deviceId).sendInput(sessionId, "Read $path")
                    }
                    path
                }
            }
            uploading = false
            uploadStatus = result.fold(onSuccess = { "Uploaded: $it" }, onFailure = { it.message ?: "Upload failed" })
        }
    }

    DisposableEffect(deviceId, sessionId) {
        SessionService.active = ActiveSession(deviceId, sessionId)
        onDispose { SessionService.active = null }
    }

    // The service suppresses notifications for the session on screen.
    // Instead, show the same event as a dismissible in-app banner.
    LaunchedEffect(deviceId, sessionId) {
        AgentEventBus.events.collect { event ->
            if (event.ptyId == sessionId &&
                event.kind in setOf("permission", "question", "finished")
            ) {
                banner = event
            }
        }
    }

    LaunchedEffect(banner) {
        if (banner != null) {
            delay(12_000)
            banner = null
        }
    }

    LaunchedEffect(deviceId, sessionId) {
        withContext(Dispatchers.IO) {
            runCatching {
                val repo = DeviceRepository(context)
                val device = repo.find(deviceId) ?: error("device not found")
                val ticket = DeviceRepository.api(context, deviceId).wsTicket()
                val fontSize = repo.terminalFontSize()
                buildString {
                    append("file:///android_asset/xterm.html")
                    append("?host=").append(Uri.encode(device.host))
                    append("&port=").append(device.port)
                    append("&session=").append(Uri.encode(sessionId))
                    append("&ticket=").append(Uri.encode(ticket))
                    append("&fontSize=").append(fontSize)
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
            val activity = context as? android.app.Activity
            activity?.window?.addFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            onDispose {
                activity?.window?.clearFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                webView?.destroy()
                webView = null
            }
        }

        Column(modifier = Modifier.fillMaxSize()) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(uploadStatus ?: "Terminal", style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f))
                Row {
                    Button(onClick = { pickImage.launch("image/*") }, enabled = !uploading) { Text(if (uploading) "Uploading…" else "Attach") }
                    Button(onClick = { webView?.evaluateJavascript("window.GoMoteCopyLast && window.GoMoteCopyLast(200)", null) }) { Text("Copy 200") }
                }
            }
            banner?.let { event ->
                Surface(
                    color = when (event.kind) {
                        "permission", "question" -> MaterialTheme.colorScheme.errorContainer
                        else -> MaterialTheme.colorScheme.secondaryContainer
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { banner = null },
                ) {
                    Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp)) {
                        Text(
                            when (event.kind) {
                                "permission" -> "Permission needed"
                                "question" -> "Claude has a question"
                                "finished" -> "Claude finished"
                                else -> event.kind
                            },
                            style = MaterialTheme.typography.labelLarge,
                        )
                        if (event.body.isNotBlank()) {
                            Text(event.body, style = MaterialTheme.typography.bodySmall)
                        }
                        if (event.kind == "finished" && (event.filesChanged > 0 || event.diffStat.isNotBlank())) {
                            Text(
                                "View diff",
                                style = MaterialTheme.typography.labelLarge,
                                color = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.clickable { onShowDiff() },
                            )
                        }
                        Text(
                            "Tap to dismiss",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            AndroidView(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
                factory = { ctx ->
                    WebView(ctx).apply {
                        settings.javaScriptEnabled = true
                        settings.domStorageEnabled = true
                        settings.allowFileAccess = true
                        settings.mixedContentMode = WebSettings.MIXED_CONTENT_ALWAYS_ALLOW
                        settings.textZoom = 100
                        addJavascriptInterface(object {
                            @android.webkit.JavascriptInterface
                            fun onFontSize(size: Int) {
                                DeviceRepository(ctx).setTerminalFontSize(size)
                            }
                            @android.webkit.JavascriptInterface
                            fun onCopy(text: String) {
                                val cm = ctx.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as android.content.ClipboardManager
                                cm.setPrimaryClip(android.content.ClipData.newPlainText("GoMote terminal", text))
                            }
                        }, "GoMote")
                        webViewClient = WebViewClient()
                        loadUrl(url)
                        webView = this
                    }
                },
            )
        }
    }
}
