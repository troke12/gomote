package dev.ocy.gomote.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.DeviceRegistry
import dev.ocy.gomote.data.TokenStore
import dev.ocy.gomote.model.SessionInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Middle screen: sessions running on one device, fetched live from the
 * agent's GET /api/sessions endpoint (T6 + T8 multi-session).
 */
@Composable
fun SessionListScreen(
    deviceId: String,
    onOpenSession: (sessionId: String) -> Unit,
) {
    val context = LocalContext.current
    val device = DeviceRegistry.byId(deviceId)
    var sessions by remember { mutableStateOf<List<SessionInfo>>(emptyList()) }

    LaunchedEffect(deviceId) {
        sessions = withContext(Dispatchers.IO) {
            runCatching {
                val token = TokenStore(context).tokenFor(deviceId)
                dev.ocy.gomote.data.AgentApi(device!!, token).listSessions()
            }.getOrDefault(emptyList())
        }
    }

    Surface {
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                Text(
                    "${device?.displayName ?: deviceId} — sessions",
                    style = MaterialTheme.typography.headlineSmall,
                )
            }
            items(sessions.size) { i ->
                val s = sessions[i]
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenSession(s.id) },
                ) {
                    Text(s.id, style = MaterialTheme.typography.titleMedium)
                    Text(
                        "${s.status} · ${s.cwd}",
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
        }
    }
}
