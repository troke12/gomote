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
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.DeviceRegistry

/**
 * Middle screen: sessions running on one device (T6).
 */
@Composable
fun SessionListScreen(
    deviceId: String,
    onOpenSession: (sessionId: String) -> Unit,
) {
    val device = DeviceRegistry.byId(deviceId)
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
            // T2/T8: fetch live via GET /api/sessions; placeholder rows for now
            items(2) { i ->
                Column(modifier = Modifier.fillMaxWidth().clickable { onOpenSession("session-$i") }) {
                    Text("session-$i", style = MaterialTheme.typography.titleMedium)
                    Text("status: running", style = MaterialTheme.typography.bodySmall)
                }
            }
        }
    }
}
