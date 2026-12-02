package dev.ocy.gomote.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.BuildConfig
import dev.ocy.gomote.data.DeviceHealth
import java.text.DateFormat
import java.util.Date

@Composable
fun DeviceHealthDot(health: DeviceHealth?) {
    val color = when (health) {
        is DeviceHealth.Online -> MaterialTheme.colorScheme.primary
        is DeviceHealth.Offline -> MaterialTheme.colorScheme.error
        DeviceHealth.Checking, null -> MaterialTheme.colorScheme.outline
    }
    Box(modifier = Modifier.size(10.dp).background(color, CircleShape))
}

@Composable
fun DeviceHealthSummary(
    health: DeviceHealth?,
    lastSeenMs: Long,
    lastSeq: Long,
    onEditToken: (() -> Unit)? = null,
) {
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        when (health) {
            is DeviceHealth.Online -> {
                Text(
                    "Online · ${health.version} · ${health.latencyMs} ms",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.primary,
                )
                if (health.updateAvailable) {
                    Text(
                        "Agent behind app (${health.version} < ${BuildConfig.VERSION_NAME})",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.tertiary,
                    )
                }
            }
            is DeviceHealth.Offline -> {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        health.reason,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                    if (health.tokenRejected && onEditToken != null) {
                        TextButton(onClick = onEditToken) { Text("Edit token") }
                    }
                }
            }
            DeviceHealth.Checking -> Text("Checking…", style = MaterialTheme.typography.bodySmall)
            null -> if (lastSeenMs > 0) {
                Text(
                    "Last seen ${DateFormat.getDateTimeInstance().format(Date(lastSeenMs))}",
                    style = MaterialTheme.typography.bodySmall,
                )
            }
        }
        if (lastSeq > 0) {
            Text("Last event seq $lastSeq", style = MaterialTheme.typography.bodySmall)
        }
    }
}
