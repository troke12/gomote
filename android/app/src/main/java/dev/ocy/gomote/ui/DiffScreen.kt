package dev.ocy.gomote.ui

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.DeviceRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

@Composable
fun DiffScreen(deviceId: String, ptyId: String, onBack: () -> Unit) {
    val context = LocalContext.current
    var text by remember { mutableStateOf("Loading diff…") }
    var truncated by remember { mutableStateOf(false) }
    LaunchedEffect(deviceId, ptyId) {
        withContext(Dispatchers.IO) {
            runCatching { DeviceRepository.api(context, deviceId).sessionDiff(ptyId) }
        }.onSuccess { raw ->
            val obj = runCatching { Json.parseToJsonElement(raw).jsonObject }.getOrNull()
            val git = obj?.get("git")?.jsonPrimitive?.booleanOrNull == true
            truncated = obj?.get("truncated")?.jsonPrimitive?.booleanOrNull == true
            text = if (!git) "Not a git repository."
            else obj["diff"]?.jsonPrimitive?.content?.ifBlank { "No diff." } ?: "No diff."
        }.onFailure { text = it.message ?: "Failed to load diff" }
    }

    Surface {
        Column(modifier = Modifier.fillMaxSize().padding(16.dp)) {
            TextButton(onClick = onBack) { Text("Back") }
            if (truncated) {
                Text("Diff truncated.", color = MaterialTheme.colorScheme.error)
            }
            Text(
                text,
                style = MaterialTheme.typography.bodySmall,
                fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace,
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState())
                    .horizontalScroll(rememberScrollState()),
            )
        }
    }
}
