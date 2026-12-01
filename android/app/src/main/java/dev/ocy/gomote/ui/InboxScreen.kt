package dev.ocy.gomote.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.Device
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.model.InboxItem
import dev.ocy.gomote.notify.AgentEventBus
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.withContext

/** One inbox row: a live session on one agent. */
private data class InboxRow(val device: Device, val item: InboxItem)

/**
 * Everything that needs the user, across every agent. Sessions waiting for
 * a permission or an answer come first; the agent itself already sorts
 * them, this keeps that order inside each device group.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun InboxScreen(
    onOpenSession: (deviceId: String, ptyId: String) -> Unit,
    onBack: () -> Unit,
) {
    val context = LocalContext.current
    val repo = remember { DeviceRepository(context) }

    var rows by remember { mutableStateOf<List<InboxRow>>(emptyList()) }
    var errors by remember { mutableStateOf<List<String>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var dismissed by remember { mutableStateOf<Set<String>>(emptySet()) }

    suspend fun load() {
        val devices = repo.devices().filter { repo.token(it.id).isNotBlank() }
        val results = withContext(Dispatchers.IO) {
            devices.map { device ->
                async {
                    device to runCatching {
                        DeviceRepository.api(context, device.id).inbox()
                    }
                }
            }.awaitAll()
        }
        rows = results.flatMap { (device, result) ->
            result.getOrNull()?.map { InboxRow(device, it) } ?: emptyList()
        }
        errors = results.mapNotNull { (device, result) ->
            result.exceptionOrNull()?.let { "${device.displayName}: ${it.message}" }
        }
        loading = false
    }

    LaunchedEffect(Unit) { load() }

    // Any event may change the state of a session: refresh, but not more
    // than once a second.
    LaunchedEffect(Unit) {
        AgentEventBus.events.collect {
            delay(1_000)
            load()
        }
    }

    Surface {
        Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Needs you", style = MaterialTheme.typography.headlineSmall)
                TextButton(onClick = onBack) { Text("Back") }
            }

            errors.forEach {
                Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            }

            if (loading) {
                Text("Loading…", modifier = Modifier.padding(top = 16.dp))
                return@Column
            }

            val visibleRows = rows.filterNot { "${it.device.id}:${it.item.ptyId}" in dismissed }

            if (visibleRows.isEmpty()) {
                Text(
                    "Nothing is waiting for you. Sessions started from the phone " +
                        "show up here when Claude asks a question.",
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.padding(top = 16.dp),
                )
                return@Column
            }

            LazyColumn(
                modifier = Modifier.fillMaxSize().padding(top = 12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                val groups = visibleRows.groupBy { it.device.id }
                groups.forEach { (deviceId, group) ->
                    val device = group.first().device
                    val urgent = group.count { it.item.state == "needs_input" }
                    item(key = "header-$deviceId") {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text(device.displayName, style = MaterialTheme.typography.titleMedium)
                            if (urgent > 0) {
                                Text(
                                    "$urgent waiting",
                                    color = MaterialTheme.colorScheme.error,
                                    style = MaterialTheme.typography.labelMedium,
                                )
                            }
                        }
                    }
                    items(group.size, key = { i -> "row-$deviceId-${group[i].item.ptyId}" }) { i ->
                        val row = group[i]
                        val rowKey = "${row.device.id}:${row.item.ptyId}"
                        val dismissState = rememberSwipeToDismissBoxState(
                            confirmValueChange = { value ->
                                if (value != SwipeToDismissBoxValue.Settled) {
                                    dismissed = dismissed + rowKey
                                    true
                                } else {
                                    false
                                }
                            },
                        )
                        SwipeToDismissBox(
                            state = dismissState,
                            backgroundContent = {},
                        ) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .background(MaterialTheme.colorScheme.surface)
                                    .clickable { onOpenSession(row.device.id, row.item.ptyId) }
                                    .padding(vertical = 4.dp),
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    StateDot(row.item.state)
                                    Text(
                                        row.item.title.ifEmpty { row.item.cwd },
                                        style = MaterialTheme.typography.titleSmall,
                                    )
                                }
                                Text(
                                    stateLabel(row.item.state) +
                                        if (row.item.lastBody.isNotBlank()) " · ${row.item.lastBody}" else "",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                Text(
                                    row.item.cwd,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

/** Coloured dot for a session state. */
@Composable
fun StateDot(state: String) {
    val color = when (state) {
        "needs_input" -> MaterialTheme.colorScheme.error
        "running" -> MaterialTheme.colorScheme.primary
        "idle" -> MaterialTheme.colorScheme.secondary
        else -> MaterialTheme.colorScheme.outline
    }
    Box(
        modifier = Modifier
            .size(10.dp)
            .background(color, CircleShape),
    )
}

/** Human label for a session state. */
fun stateLabel(state: String): String = when (state) {
    "needs_input" -> "needs you"
    "running" -> "running"
    "idle" -> "idle"
    "exited" -> "ended"
    else -> state
}
