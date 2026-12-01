package dev.ocy.gomote

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import dev.ocy.gomote.ui.DeviceListScreen
import dev.ocy.gomote.ui.ProjectListScreen
import dev.ocy.gomote.ui.SessionPickerScreen
import dev.ocy.gomote.ui.SettingsScreen
import dev.ocy.gomote.ui.TerminalScreen

/**
 * Navigation: devices → projects/{deviceId} → sessions/{deviceId}?project=…
 *             → terminal/{deviceId}/{sessionId}, plus settings.
 */
class MainActivity : ComponentActivity() {

    private val notificationPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }

        setContent {
            val nav = rememberNavController()
            NavHost(nav, startDestination = "devices") {
                composable("devices") {
                    DeviceListScreen(
                        onOpenDevice = { nav.navigate("projects/$it") },
                        onOpenSettings = { nav.navigate("settings") },
                    )
                }
                composable("projects/{deviceId}") { entry ->
                    val deviceId = entry.arguments?.getString("deviceId").orEmpty()
                    ProjectListScreen(
                        deviceId = deviceId,
                        onOpenProject = { path ->
                            nav.navigate("sessions/$deviceId?project=${encode(path)}")
                        },
                        onBack = { nav.popBackStack() },
                    )
                }
                composable("sessions/{deviceId}?project={project}") { entry ->
                    val deviceId = entry.arguments?.getString("deviceId").orEmpty()
                    val project = entry.arguments?.getString("project").orEmpty()
                    SessionPickerScreen(
                        deviceId = deviceId,
                        projectPath = project,
                        onOpened = { ptyId -> nav.navigate("terminal/$deviceId/$ptyId") },
                        onBack = { nav.popBackStack() },
                    )
                }
                composable("terminal/{deviceId}/{sessionId}") { entry ->
                    TerminalScreen(
                        deviceId = entry.arguments?.getString("deviceId").orEmpty(),
                        sessionId = entry.arguments?.getString("sessionId").orEmpty(),
                    )
                }
                composable("settings") {
                    SettingsScreen(onBack = { nav.popBackStack() })
                }
            }
        }
    }

    private fun encode(value: String): String =
        java.net.URLEncoder.encode(value, "UTF-8")
}
