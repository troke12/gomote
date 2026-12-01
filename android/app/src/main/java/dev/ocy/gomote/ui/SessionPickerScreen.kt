package dev.ocy.gomote.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.model.ClaudeSession
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Saved Claude sessions in one folder. Tapping resumes it in a PTY
 * (`claude --resume <id>`) and opens the live TUI.
 */
@Composable
fun SessionPickerScreen(
    deviceId: String,
    projectPath: String,
    onOpened: (ptySessionId: String) -> Unit,
    onBack: () -> Unit,
) {
    val context = LocalContext.current
    val repo = remember { DeviceRepository(context) }
    val scope = rememberCoroutineScope()

    var sessions by remember { mutableStateOf<List<ClaudeSession>>(emptyList()) }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(true) }
    var opening by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(deviceId, projectPath) {
        withContext(Dispatchers.IO) {
            runCatching { DeviceRepository.api(context, deviceId).projectSessions(projectPath) }
        }.onSuccess { sessions = it }
            .onFailure { error = it.message ?: "failed to load sessions" }
        loading = false
    }

    fun open(s: ClaudeSession) {
        if (opening != null) return
        opening = s.id
        error = null
        scope.launch {
            withContext(Dispatchers.IO) {
                runCatching {
                    DeviceRepository.api(context, deviceId).resumeSession(s.id, s.project)
                }
            }.onSuccess { onOpened(it.id) }
                .onFailure { error = it.message ?: "failed to open session" }
            opening = null
        }
    }

    Surface {
        Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    projectPath.substringAfterLast('/').ifEmpty { projectPath },
                    style = MaterialTheme.typography.headlineSmall,
                )
                TextButton(onClick = onBack) { Text("Back") }
            }
            Text(projectPath, style = MaterialTheme.typography.bodySmall)

            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }

            if (loading) {
                Text("Loading sessions…", modifier = Modifier.padding(top = 16.dp))
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(top = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    items(sessions.size) { i ->
                        val s = sessions[i]
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { open(s) },
                        ) {
                            Text(
                                s.title.ifEmpty { s.id.take(8) },
                                style = MaterialTheme.typography.titleMedium,
                            )
                            Text(
                                buildString {
                                    if (s.running) append("running · ")
                                    if (s.modified.isNotEmpty()) append(s.modified)
                                },
                                style = MaterialTheme.typography.bodySmall,
                            )
                            if (opening == s.id) {
                                Text("Opening…", style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
            }
        }
    }
}
