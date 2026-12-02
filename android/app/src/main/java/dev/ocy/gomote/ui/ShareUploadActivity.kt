package dev.ocy.gomote.ui

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.model.InboxItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class ShareUploadActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val uri = intent?.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
        val mime = intent?.type ?: contentResolver.getType(uri ?: Uri.EMPTY) ?: "image/png"
        setContent {
            MaterialTheme {
                Surface {
                    if (uri == null) {
                        Text("No image received.", modifier = Modifier.padding(24.dp))
                        return@Surface
                    }
                    ShareUploadScreen(uri = uri, mime = mime, onDone = { finish() })
                }
            }
        }
    }
}

private data class Target(val deviceId: String, val deviceName: String, val item: InboxItem)

@Composable
private fun ShareUploadScreen(uri: Uri, mime: String, onDone: () -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val repo = remember { DeviceRepository(context) }
    val scope = rememberCoroutineScope()
    var targets by remember { mutableStateOf<List<Target>>(emptyList()) }
    var status by remember { mutableStateOf("Loading sessions…") }
    var busy by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) {
        val devices = repo.devices().filter { repo.token(it.id).isNotBlank() }
        val rows = withContext(Dispatchers.IO) {
            devices.flatMap { device ->
                runCatching { DeviceRepository.api(context, device.id).inbox() }
                    .getOrDefault(emptyList())
                    .map { Target(device.id, device.displayName, it) }
            }
        }
        targets = rows
        status = if (rows.isEmpty()) "No live sessions. Open a session from GoMote first." else "Pick a session"
    }

    fun upload(target: Target) {
        if (busy) return
        busy = true
        status = "Uploading…"
        scope.launch {
            val result = withContext(Dispatchers.IO) {
                runCatching {
                    val bytes = context.contentResolver.openInputStream(uri)?.use { it.readBytes() }
                        ?: error("Could not read image")
                    if (bytes.size > 10 * 1024 * 1024) error("Image is over 10 MB")
                    val name = "share-" + System.currentTimeMillis() + when {
                        mime.contains("png") -> ".png"
                        mime.contains("webp") -> ".webp"
                        else -> ".jpg"
                    }
                    val raw = DeviceRepository.api(context, target.deviceId).uploadImage(target.item.ptyId, bytes, name, mime)
                    val path = Regex("\"path\"\\s*:\\s*\"([^\"]+)\"").find(raw)?.groupValues?.get(1) ?: error("Bad upload response")
                    if (DeviceRepository(context).uploadAutoSend()) {
                        DeviceRepository.api(context, target.deviceId).sendInput(target.item.ptyId, "Read $path")
                    }
                    path
                }
            }
            busy = false
            result.onSuccess { path ->
                status = "Uploaded: $path"
            }.onFailure { status = it.message ?: "Upload failed" }
        }
    }

    Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("Upload screenshot to GoMote", style = MaterialTheme.typography.headlineSmall)
        Text(status, style = MaterialTheme.typography.bodyMedium)
        LazyColumn(modifier = Modifier.weight(1f, fill = false), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(targets.size) { i ->
                val t = targets[i]
                Column(modifier = Modifier.fillMaxWidth().clickable(enabled = !busy) { upload(t) }.padding(8.dp)) {
                    Text("${t.deviceName} · ${t.item.title.ifBlank { t.item.cwd }}", style = MaterialTheme.typography.titleSmall)
                    Text(t.item.cwd, style = MaterialTheme.typography.bodySmall)
                }
            }
        }
        Button(onClick = onDone, enabled = !busy) { Text("Close") }
    }
}
