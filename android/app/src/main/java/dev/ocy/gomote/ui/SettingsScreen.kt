package dev.ocy.gomote.ui

import android.os.Handler
import android.os.Looper
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import dev.ocy.gomote.data.Device
import dev.ocy.gomote.data.DeviceHealth
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.BuildConfig
import dev.ocy.gomote.data.checkDeviceHealth
import dev.ocy.gomote.discovery.DiscoveryClient
import dev.ocy.gomote.notify.ServiceWatchdog
import dev.ocy.gomote.notify.SessionService
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Manage agents: add / edit / delete devices, store their bearer token,
 * and scan the tailnet for `_gomote._tcp` advertisements.
 */
@Composable
fun SettingsScreen(onBack: () -> Unit, onPair: () -> Unit) {
    val context = LocalContext.current
    val repo = remember { DeviceRepository(context) }
    val discovery = remember { DiscoveryClient(context) }
    val main = remember { Handler(Looper.getMainLooper()) }
    val scope = rememberCoroutineScope()

    var devices by remember { mutableStateOf(repo.devices()) }
    var editingId by remember { mutableStateOf<String?>(null) }
    var name by remember { mutableStateOf("") }
    var host by remember { mutableStateOf("") }
    var port by remember { mutableStateOf("8090") }
    var token by remember { mutableStateOf("") }
    var found by remember { mutableStateOf<List<Triple<String, String, Int>>>(emptyList()) }
    var scanning by remember { mutableStateOf(false) }
    var background by remember { mutableStateOf(repo.backgroundNotifications()) }
    var autoSend by remember { mutableStateOf(repo.uploadAutoSend()) }
    var health by remember { mutableStateOf<Map<String, DeviceHealth>>(emptyMap()) }

    fun testConnection(id: String) {
        val d = repo.find(id) ?: return
        health = health + (id to DeviceHealth.Checking)
        scope.launch {
            val result = withContext(Dispatchers.IO) {
                checkDeviceHealth(DeviceRepository.api(context, id), BuildConfig.VERSION_NAME)
            }
            if (result is DeviceHealth.Online) repo.setLastSeen(id, System.currentTimeMillis())
            health = health + (id to result)
        }
    }

    fun resetForm() {
        editingId = null; name = ""; host = ""; port = "8090"; token = ""
    }

    fun loadForm(id: String) {
        val d = repo.find(id) ?: return
        editingId = d.id; name = d.displayName; host = d.host
        port = d.port.toString(); token = repo.token(d.id)
    }

    fun save() {
        val cleanName = name.trim()
        val cleanHost = host.trim()
        val cleanPort = port.trim().toIntOrNull() ?: 8090
        if (cleanName.isEmpty() || cleanHost.isEmpty()) return
        val id = editingId ?: cleanName.lowercase().replace(Regex("[^a-z0-9]+"), "-")
        repo.upsert(Device(id, cleanName, cleanHost, cleanPort), token.trim())
        devices = repo.devices()
        resetForm()
    }

    Surface {
        Column(
            modifier = Modifier.fillMaxSize().padding(16.dp).verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("Settings", style = MaterialTheme.typography.headlineMedium)
                TextButton(onClick = onBack) { Text("Back") }
            }

            // ---- background notifications ----
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("Background notifications", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "Keeps agents connected so Allow/Deny/Reply arrive while the app is closed.",
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
                Switch(
                    checked = background,
                    onCheckedChange = { on ->
                        repo.setBackgroundNotifications(on)
                        background = on
                        if (on) SessionService.start(context) else SessionService.stop(context)
                    },
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("Require unlock for approvals", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "Ask for biometrics/device credential before Allow/Deny from the shade.",
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
                var unlock by remember { mutableStateOf(repo.unlockForApprovals()) }
                Switch(
                    checked = unlock,
                    onCheckedChange = { on ->
                        repo.setUnlockForApprovals(on)
                        unlock = on
                    },
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("Auto-send uploads", style = MaterialTheme.typography.titleMedium)
                    Text("After uploading an image, send `Read <path>` + Enter to the session.", style = MaterialTheme.typography.bodySmall)
                }
                Switch(checked = autoSend, onCheckedChange = { repo.setUploadAutoSend(it); autoSend = it })
            }
            Text(
                "Hooks: run  gomote-agent install-hooks  on each machine.",
                style = MaterialTheme.typography.bodySmall,
            )
            val ignoring = ServiceWatchdog.isIgnoringBatteryOptimizations(context)
            Text(
                if (ignoring) "Battery optimisation: exempt" else "Battery optimisation: not optimised (may kill background notifications)",
                style = MaterialTheme.typography.bodySmall,
                color = if (ignoring) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
            )
            if (!ignoring) {
                TextButton(onClick = {
                    context.startActivity(
                        android.content.Intent(android.provider.Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
                            data = android.net.Uri.parse("package:${context.packageName}")
                        }
                    )
                }) { Text("Request battery exemption") }
            }

            // ---- registered devices ----
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
            ) {
                Text("Agents", style = MaterialTheme.typography.titleMedium)
                Button(onClick = onPair) { Text("Pair with QR") }
            }
            if (devices.isEmpty()) {
                Text("None yet — add one below.", style = MaterialTheme.typography.bodyMedium)
            }
            devices.forEach { d ->
                Column(modifier = Modifier.fillMaxWidth()) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text("${d.displayName}  ·  ${d.host}:${d.port}")
                        Row {
                            TextButton(onClick = { testConnection(d.id) }) { Text("Test") }
                            TextButton(onClick = { loadForm(d.id) }) { Text("Edit") }
                            TextButton(onClick = {
                                repo.delete(d.id); devices = repo.devices()
                            }) { Text("Delete") }
                        }
                    }
                    DeviceHealthSummary(
                        health = health[d.id],
                        lastSeenMs = repo.lastSeen(d.id),
                        lastSeq = repo.lastEventSeq(d.id),
                        onEditToken = { loadForm(d.id) },
                    )
                    val enabled = repo.deviceEnabled(d.id)
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("Watch device in background", style = MaterialTheme.typography.bodySmall)
                        Switch(checked = enabled, onCheckedChange = { v -> repo.setDeviceEnabled(d.id, v); devices = repo.devices(); if (background) SessionService.start(context) })
                    }
                    var qh by remember(d.id) { mutableStateOf(repo.quietHoursEnabled(d.id)) }
                    var qhStart by remember(d.id) { mutableStateOf(repo.quietHoursStart(d.id).toString()) }
                    var qhEnd by remember(d.id) { mutableStateOf(repo.quietHoursEnd(d.id).toString()) }
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("Quiet hours mute finished", style = MaterialTheme.typography.bodySmall)
                        Switch(checked = qh, onCheckedChange = { v -> repo.setQuietHoursEnabled(d.id, v); qh = v })
                    }
                    if (qh) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedTextField(value = qhStart, onValueChange = { qhStart = it.filter(Char::isDigit).take(4); it.toIntOrNull()?.let { m -> repo.setQuietHours(d.id, m.coerceIn(0,1439), qhEnd.toIntOrNull()?.coerceIn(0,1439) ?: 420) } }, label = { Text("Start min") }, modifier = Modifier.weight(1f))
                            OutlinedTextField(value = qhEnd, onValueChange = { qhEnd = it.filter(Char::isDigit).take(4); it.toIntOrNull()?.let { m -> repo.setQuietHours(d.id, qhStart.toIntOrNull()?.coerceIn(0,1439) ?: 1320, m.coerceIn(0,1439)) } }, label = { Text("End min") }, modifier = Modifier.weight(1f))
                        }
                    }
                }
            }

            // ---- scan ----
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(
                    onClick = {
                        if (scanning) return@Button
                        found = emptyList(); scanning = true
                        discovery.scan(
                            onFound = { n, h, p ->
                                main.post { found = found + Triple(n, h, p) }
                            },
                            onFinished = { main.post { scanning = false } },
                        )
                        scope.launch {
                            delay(5000)
                            discovery.stop()
                            scanning = false
                        }
                    },
                ) { Text(if (scanning) "Scanning…" else "Scan network") }
            }
            found.forEach { (n, h, p) ->
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text("$n · $h:$p", style = MaterialTheme.typography.bodySmall)
                    TextButton(onClick = {
                        editingId = null; name = n; host = h; port = p.toString()
                    }) { Text("Use") }
                }
            }

            // ---- add / edit form ----
            Text(
                if (editingId == null) "Add agent" else "Edit agent",
                style = MaterialTheme.typography.titleMedium,
            )
            OutlinedTextField(
                value = name, onValueChange = { name = it },
                label = { Text("Name (e.g. laptop)") },
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = host, onValueChange = { host = it },
                label = { Text("Host (MagicDNS name or tailnet IP)") },
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = port, onValueChange = { port = it },
                label = { Text("Port") },
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = token, onValueChange = { token = it },
                label = { Text("Bearer token") },
                modifier = Modifier.fillMaxWidth(),
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = { save() }) { Text("Save") }
                TextButton(onClick = { resetForm() }) { Text("Clear") }
            }
        }
    }
}
