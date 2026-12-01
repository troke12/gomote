package dev.ocy.gomote

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import dev.ocy.gomote.ui.DeviceListScreen
import dev.ocy.gomote.ui.TerminalScreen

/**
 * Single-activity host. Navigation graph:
 *   devices → terminal/{deviceId}/{sessionId}
 */
class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            val navController = rememberNavController()
            NavHost(navController, startDestination = "devices") {
                composable("devices") {
                    DeviceListScreen(
                        onOpenSession = { deviceId, sessionId ->
                            navController.navigate("terminal/$deviceId/$sessionId")
                        },
                    )
                }
                composable("terminal/{deviceId}/{sessionId}") { entry ->
                    TerminalScreen(
                        deviceId = entry.arguments?.getString("deviceId").orEmpty(),
                        sessionId = entry.arguments?.getString("sessionId").orEmpty(),
                    )
                }
            }
        }
    }
}
