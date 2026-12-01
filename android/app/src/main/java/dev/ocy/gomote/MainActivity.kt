package dev.ocy.gomote

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import dev.ocy.gomote.ui.DeviceListScreen
import dev.ocy.gomote.ui.SessionListScreen
import dev.ocy.gomote.ui.TerminalScreen

/**
 * Navigation graph: devices → sessions/{deviceId} → terminal/{deviceId}/{sessionId}
 */
class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            val navController = rememberNavController()
            NavHost(navController, startDestination = "devices") {
                composable("devices") {
                    DeviceListScreen(
                        onOpenDevice = { deviceId ->
                            navController.navigate("sessions/$deviceId")
                        },
                    )
                }
                composable("sessions/{deviceId}") { entry ->
                    val deviceId = entry.arguments?.getString("deviceId").orEmpty()
                    SessionListScreen(
                        deviceId = deviceId,
                        onOpenSession = { sessionId ->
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
