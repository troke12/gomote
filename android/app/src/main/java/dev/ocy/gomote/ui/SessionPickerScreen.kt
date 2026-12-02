package dev.ocy.gomote.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.model.ClaudeSession
import dev.ocy.gomote.notify.AgentEventBus
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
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
    var query by remember { mutableStateOf("") }
    var renameTarget by remember { mutableStateOf<ClaudeSession?>(null) }
    var renameText by remember { mutableStateOf("") }
    var archiveTarget by remember { mutableStateOf<ClaudeSession?>(null) }

    suspend fun reload() {
        error = null
        withContext(Dispatchers.IO) {
            runCatching { DeviceRepository.api(context, deviceId).projectSessions(projectPath) }
        }.onSuccess {
            sessions = it.sortedWith(
                compareBy<ClaudeSession> { s ->
                    when (s.state) {
                        "needs_input" -> 0
                        "running" -> 1
                        "idle" -> 2
                        else -> 3
                    }
                }.thenByDescending { it.modified },
            )
        }.onFailure { error = it.message ?: "failed to load sessions" }
        loading = false
    }

    LaunchedEffect(deviceId, projectPath) {
        reload()
        // The service owns /ws/events; any event can change a session's
        // state, so refresh (at most once a second).
        AgentEventBus.events.collect {
            delay(1_000)
            reload()
        }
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

    fun createNew() {
        if (opening != null) return
        opening = "new"
        error = null
        scope.launch {
            withContext(Dispatchers.IO) {
                runCatching { DeviceRepository.api(context, deviceId).createSession(projectPath, "") }
            }.onSuccess { onOpened(it.id) }
                .onFailure { error = it.message ?: "failed to create session" }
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
                Row {
                    TextButton(onClick = { createNew() }, enabled = opening == null) { Text("New") }
                    TextButton(onClick = onBack) { Text("Back") }
                }
            }
            Text(projectPath, style = MaterialTheme.typography.bodySmall)
            OutlinedTextField(
                value = query, onValueChange = { query = it },
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                label = { Text("Search sessions") },
                singleLine = true,
            )

            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }

            if (loading) {
                Text("Loading sessions…", modifier = Modifier.padding(top = 16.dp))
            } else {
                val filtered = if (query.isBlank()) sessions else {
                    val q = query.trim().lowercase()
                    sessions.filter { s ->
                        s.title.lowercase().contains(q) || s.id.lowercase().contains(q) || s.project.lowercase().contains(q)
                    }
                }
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(top = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    items(filtered.size) { i ->
                        val s = filtered[i]
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { open(s) },
                        ) {
                            Text(
                                s.title.ifEmpty { s.id.take(8) },
                                style = MaterialTheme.typography.titleMedium,
                            )
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                StateDot(s.state)
                                Text(
                                    buildString {
                                        append(stateLabel(s.state))
                                        if (s.modified.isNotEmpty()) append(" · ${s.modified}")
                                    },
                                    style = MaterialTheme.typography.bodySmall,
                                )
                            }
                            if (s.lastBody.isNotBlank()) {
                                Text(
                                    s.lastBody,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            if (opening == s.id) {
                                Text("Opening…", style = MaterialTheme.typography.bodySmall)
                            }
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                TextButton(onClick = { renameTarget = s; renameText = s.title }) { Text("Rename") }
                                if (s.running && s.ptyId.isNotBlank()) {
                                    TextButton(onClick = {
                                        scope.launch {
                                            withContext(Dispatchers.IO) {
                                                runCatching { DeviceRepository.api(context, deviceId).deleteSession(s.ptyId) }
                                            }.onFailure { error = it.message }
                                            reload()
                                        }
                                    }) { Text("Kill") }
                                }
                                TextButton(onClick = { archiveTarget = s }) { Text("Archive") }
                            }
                        }
                    }
                }
            }

            renameTarget?.let { target ->
                AlertDialog(
                    onDismissRequest = { renameTarget = null },
                    title = { Text("Rename session") },
                    text = {
                        OutlinedTextField(value = renameText, onValueChange = { renameText = it }, label = { Text("Alias") })
                    },
                    confirmButton = {
                        Button(onClick = {
                            val s = target
                            scope.launch {
                                withContext(Dispatchers.IO) {
                                    runCatching { DeviceRepository.api(context, deviceId).aliasSession(s.id, renameText.trim()) }
                                }.onFailure { error = it.message }
                                renameTarget = null
                                reload()
                            }
                        }) { Text("Save") }
                    },
                    dismissButton = { TextButton(onClick = { renameTarget = null }) { Text("Cancel") } },
                )
            }

            archiveTarget?.let { target ->
                var confirm by remember(target.id) { mutableStateOf("") }
                AlertDialog(
                    onDismissRequest = { archiveTarget = null },
                    title = { Text("Archive session history?") },
                    text = {
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("This moves ${target.id.take(8)}.jsonl into ~/.config/gomote/archive/. Type ARCHIVE to confirm.")
                            OutlinedTextField(value = confirm, onValueChange = { confirm = it }, label = { Text("Type ARCHIVE") })
                        }
                    },
                    confirmButton = {
                        Button(onClick = {
                            scope.launch {
                                withContext(Dispatchers.IO) {
                                    runCatching { DeviceRepository.api(context, deviceId).archiveSession(target.id, confirm) }
                                }.onFailure { error = it.message }
                                archiveTarget = null
                                reload()
                            }
                        }, enabled = confirm == "ARCHIVE") { Text("Archive") }
                    },
                    dismissButton = { TextButton(onClick = { archiveTarget = null }) { Text("Cancel") } },
                )
            }
        }
    }
}
