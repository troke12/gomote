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
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import dev.ocy.gomote.data.DeviceRepository

/**
 * Root screen: machines registered in Settings.
 */
@Composable
fun DeviceListScreen(
    onOpenDevice: (deviceId: String) -> Unit,
    onOpenInbox: () -> Unit,
    onOpenSettings: () -> Unit,
    onPair: () -> Unit,
) {
    val context = LocalContext.current
    val repo = remember { DeviceRepository(context) }
    var devices by remember { mutableStateOf(repo.devices()) }

    // Re-read the list whenever the screen comes back to the foreground
    // (e.g. after adding a device in Settings).
    val lifecycleOwner = androidx.compose.ui.platform.LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) devices = repo.devices()
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    Surface {
        Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("GoMote", style = MaterialTheme.typography.headlineMedium)
                Row {
                    TextButton(onClick = onOpenInbox) { Text("Inbox") }
                    TextButton(onClick = onPair) { Text("Pair") }
                    TextButton(onClick = onOpenSettings) { Text("Settings") }
                }
            }

            if (devices.isEmpty()) {
                Text(
                    "No agents yet. Tap Pair to scan the QR from\n`gomote-agent pair`, or add one in Settings.",
                    style = MaterialTheme.typography.bodyLarge,
                    modifier = Modifier.padding(top = 24.dp),
                )
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(top = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    items(devices.size) { i ->
                        val d = devices[i]
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { onOpenDevice(d.id) }
                                .padding(vertical = 6.dp),
                        ) {
                            Text(d.displayName, style = MaterialTheme.typography.titleLarge)
                            Text(
                                "${d.host}:${d.port}",
                                style = MaterialTheme.typography.bodySmall,
                            )
                        }
                    }
                }
            }
        }
    }
}
