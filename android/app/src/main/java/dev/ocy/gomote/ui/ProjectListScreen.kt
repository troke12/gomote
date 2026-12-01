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
import dev.ocy.gomote.model.Project
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Folders on one machine that already contain Claude Code sessions.
 */
@Composable
fun ProjectListScreen(
    deviceId: String,
    onOpenProject: (path: String) -> Unit,
    onBack: () -> Unit,
) {
    val context = LocalContext.current
    val repo = remember { DeviceRepository(context) }
    val scope = rememberCoroutineScope()
    val device = remember(deviceId) { repo.find(deviceId) }

    var projects by remember { mutableStateOf<List<Project>>(emptyList()) }
    var error by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(true) }

    suspend fun reload() {
        loading = true
        error = null
        withContext(Dispatchers.IO) {
            runCatching { DeviceRepository.api(context, deviceId).projects() }
        }.onSuccess { projects = it }
            .onFailure { error = it.message ?: "failed to load projects" }
        loading = false
    }

    LaunchedEffect(deviceId) { reload() }

    Surface {
        Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    device?.displayName ?: deviceId,
                    style = MaterialTheme.typography.headlineSmall,
                )
                Row {
                    TextButton(onClick = { scope.launch { reload() } }) { Text("Refresh") }
                    TextButton(onClick = onBack) { Text("Back") }
                }
            }

            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }

            when {
                loading -> Text("Loading folders…", modifier = Modifier.padding(top = 16.dp))
                projects.isEmpty() -> Text(
                    "No Claude Code sessions found on this machine.\n" +
                        "Run `claude` once in WSL, then pull to refresh.",
                    modifier = Modifier.padding(top = 16.dp),
                )
                else -> LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(top = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    items(projects.size) { i ->
                        val p = projects[i]
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { onOpenProject(p.path) },
                        ) {
                            Text(p.name, style = MaterialTheme.typography.titleMedium)
                            Text(
                                "${p.path} · ${p.sessionCount} session(s)",
                                style = MaterialTheme.typography.bodySmall,
                            )
                        }
                    }
                }
            }
        }
    }
}
