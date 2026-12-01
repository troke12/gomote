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

/**
 * Root screen: the machines (devices) running a GoMote agent.
 * Static list for now — auto-discovery lands in T10.
 */
@Composable
fun DeviceListScreen(
    onOpenSession: (deviceId: String, sessionId: String) -> Unit,
) {
    val devices = listOf("laptop" to "laptop.tailnet.ts.net", "desktop" to "desktop.tailnet.ts.net")
    Surface {
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item { Text("GoMote", style = MaterialTheme.typography.headlineMedium) }
            items(devices.size) { i ->
                val (name, host) = devices[i]
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onOpenSession(name, "demo") },
                ) {
                    Text(name, style = MaterialTheme.typography.titleLarge)
                    Text(host, style = MaterialTheme.typography.bodySmall)
                }
            }
        }
    }
}
