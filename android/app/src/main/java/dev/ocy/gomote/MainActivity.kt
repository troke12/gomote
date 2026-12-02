package dev.ocy.gomote

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.core.content.ContextCompat
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import dev.ocy.gomote.ui.DeviceListScreen
import dev.ocy.gomote.ui.DiffScreen
import dev.ocy.gomote.ui.InboxScreen
import dev.ocy.gomote.ui.PairScreen
import dev.ocy.gomote.ui.ProjectListScreen
import dev.ocy.gomote.ui.SessionPickerScreen
import dev.ocy.gomote.ui.SettingsScreen
import dev.ocy.gomote.ui.TerminalScreen
import kotlinx.coroutines.flow.MutableStateFlow

/**
 * Navigation: devices → projects/{deviceId} → sessions/{deviceId}?project=…
 *             → terminal/{deviceId}/{sessionId}, plus settings.
 *
 * Also handles `gomote://session/<deviceId>/<ptyId>` from notifications.
 */
class MainActivity : ComponentActivity() {

    private val notificationPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    private val pendingLink = MutableStateFlow<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        pendingLink.value = routeFrom(intent)

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }

        setContent {
            val nav = rememberNavController()
            val link by pendingLink.collectAsState()
            LaunchedEffect(link) {
                val route = link ?: return@LaunchedEffect
                nav.navigate(route)
                pendingLink.value = null
            }
            NavHost(nav, startDestination = "devices") {
                composable("devices") {
                    DeviceListScreen(
                        onOpenDevice = { nav.navigate("projects/$it") },
                        onOpenInbox = { nav.navigate("inbox") },
                        onOpenSettings = { nav.navigate("settings") },
                        onPair = { nav.navigate("pair") },
                    )
                }
                composable("inbox") {
                    InboxScreen(
                        onOpenSession = { deviceId, ptyId ->
                            nav.navigate("terminal/$deviceId/$ptyId")
                        },
                        onBack = { nav.popBackStack() },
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
                    val deviceId = entry.arguments?.getString("deviceId").orEmpty()
                    val sessionId = entry.arguments?.getString("sessionId").orEmpty()
                    TerminalScreen(
                        deviceId = deviceId,
                        sessionId = sessionId,
                        onShowDiff = { nav.navigate("diff/$deviceId/$sessionId") },
                    )
                }
                composable("diff/{deviceId}/{sessionId}") { entry ->
                    DiffScreen(
                        deviceId = entry.arguments?.getString("deviceId").orEmpty(),
                        ptyId = entry.arguments?.getString("sessionId").orEmpty(),
                        onBack = { nav.popBackStack() },
                    )
                }
                composable("settings") {
                    SettingsScreen(
                        onBack = { nav.popBackStack() },
                        onPair = { nav.navigate("pair") },
                    )
                }
                composable("pair") {
                    PairScreen(
                        onPaired = { deviceId ->
                            nav.navigate("projects/$deviceId") { popUpTo("devices") }
                        },
                        onBack = { nav.popBackStack() },
                    )
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        pendingLink.value = routeFrom(intent)
    }

    /** `gomote://session/<device>/<pty>` → `terminal/<device>/<pty>`. */
    private fun routeFrom(intent: Intent?): String? {
        val uri = intent?.data ?: return null
        if (uri.scheme != "gomote" || uri.host != "session") return null
        val segments = uri.pathSegments
        if (segments.size < 2 || segments[0].isEmpty() || segments[1].isEmpty()) return null
        return "terminal/${segments[0]}/${segments[1]}"
    }

    private fun encode(value: String): String =
        java.net.URLEncoder.encode(value, "UTF-8")
}
