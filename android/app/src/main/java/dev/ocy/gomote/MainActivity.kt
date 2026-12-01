package dev.ocy.gomote

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import dev.ocy.gomote.ui.DeviceListScreen

/**
 * Entry point. State root: device list → terminal screen.
 */
class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // TODO fase 2: load device list dari state/SharedPreferences,
        // lalu navigasi ke DeviceListScreen → TerminalScreen.
        setContent {
            DeviceListScreen(
                devices = listOf("laptop", "desktop"),
                onOpenDevice = { /* TODO: navigasi ke TerminalScreen */ },
            )
        }
    }
}
