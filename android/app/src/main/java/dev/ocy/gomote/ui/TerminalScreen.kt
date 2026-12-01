package dev.ocy.gomote.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.WsClient

/**
 * Live terminal for one session. The WebSocket client streams output;
 * the input bar sends text (Enter appended by the agent).
 */
@Composable
fun TerminalScreen(deviceId: String, sessionId: String) {
    val lines = remember { mutableStateListOf<String>() }
    var input by remember { mutableStateOf("") }
    val client = remember {
        WsClient(host = deviceId, sessionId = sessionId) { line -> lines.add(line) }
    }

    Column(
        modifier = Modifier.fillMaxSize().padding(8.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState()),
        ) {
            lines.forEach { Text(it, fontFamily = FontFamily.Monospace) }
        }
        OutlinedTextField(
            value = input,
            onValueChange = { input = it },
            modifier = Modifier.fillMaxWidth(),
        )
        Button(onClick = {
            client.sendInput(input)
            lines.add("> $input")
            input = ""
        }) { Text("Send") }
    }
}
