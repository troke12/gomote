package dev.ocy.gomote.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

/**
 * Layar 1: daftar device (laptop, desktop) + session Claude di dalamnya.
 * Device statik dulu (fase 2); auto-discover menyusul.
 */
@Composable
fun DeviceListScreen(
    devices: List<String>,
    onOpenDevice: (String) -> Unit,
) {
    Column(
        modifier = Modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("GoMote", style = MaterialTheme.typography.headlineMedium)
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(devices.size) { i ->
                Button(
                    onClick = { onOpenDevice(devices[i]) },
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(devices[i]) }
            }
        }
    }
}
