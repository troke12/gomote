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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.WsClient
import dev.ocy.gomote.notify.Notifier
import dev.ocy.gomote.vt.VtRenderer

/**
 * Live terminal for one session: WebSocket output → colored text via
 * the T12 VT renderer, input bar → agent → PTY. Idle frames raise a
 * system notification (T11).
 */
@Composable
fun TerminalScreen(deviceId: String, sessionId: String) {
    val context = LocalContext.current
    val lines = remember { mutableStateListOf<String>() }
    var input by remember { mutableStateOf("") }
    val scroll = rememberScrollState()
    val vt = remember { VtRenderer() }

    LaunchedEffect(Unit) { Notifier.ensureChannel(context) }

    val client = remember(deviceId, sessionId) {
        WsClient(
            host = deviceId,
            sessionId = sessionId,
            onOutput = { raw -> lines.add(raw) },
            onIdle = {
                Notifier.notifyDone(
                    context, "GoMote", "Claude finished responding",
                )
            },
        )
    }

    LaunchedEffect(Unit) { client.connect() }

    Column(
        modifier = Modifier.fillMaxSize().padding(8.dp),
        verticalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(scroll),
        ) {
            lines.forEach { raw ->
                val spans = vt.render(raw)
                Text(
                    AnnotatedString().also { ann ->
                        spans.forEach { s ->
                            ann.append(s.text, SpanStyle(color = s.color))
                        }
                    },
                    fontFamily = FontFamily.Monospace,
                    color = Color.Unspecified,
                )
            }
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
