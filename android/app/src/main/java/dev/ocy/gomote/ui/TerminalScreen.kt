package dev.ocy.gomote.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp

/**
 * Layar 2: terminal live. Output streaming dari agent (WebSocket)
 * di-render apa adanya; input bar mengirim prompt + Enter.
 *
 * TODO fase 2: render ANSI, auto-scroll, replay scrollback.
 */
@Composable
fun TerminalScreen(sessionId: String) {
    val lines = remember { mutableStateListOf<String>() }
    var input by remember { mutableStateOf("") }

    Column(
        modifier = Modifier.fillMaxSize().padding(8.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        // Output stream — monospace, dark
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState()),
        ) {
            lines.forEach { Text(it, fontFamily = FontFamily.Monospace) }
        }

        // Input bar
        OutlinedTextField(
            value = input,
            onValueChange = { input = it },
            modifier = Modifier.fillMaxWidth(),
        )
        Button(onClick = { /* TODO: kirim input → WS → PTY; input = "" */ }) {
            Text("Send")
        }
    }
}
