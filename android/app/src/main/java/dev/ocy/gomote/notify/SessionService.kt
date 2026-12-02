package dev.ocy.gomote.notify

import android.app.Notification
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import dev.ocy.gomote.MainActivity
import dev.ocy.gomote.data.AgentApi
import dev.ocy.gomote.model.AgentEvent
import dev.ocy.gomote.data.Device
import dev.ocy.gomote.data.DeviceRepository
import dev.ocy.gomote.data.SettingsStore
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.time.Duration
import java.time.Instant
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import kotlin.math.min
import kotlin.random.Random

/**
 * Keeps one WebSocket per enabled agent alive while the app is backgrounded,
 * because Android freezes sockets when the process is not in the foreground.
 *
 * Events arrive on /ws/events (replayed from the stored seq after a
 * reconnect) and become notifications. The service itself shows a silent,
 * ongoing "Watching N sessions" notification with a Stop action.
 */
class SessionService : Service() {

    private val http = OkHttpClient.Builder()
        .pingInterval(30, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.SECONDS)
        .build()

    private val json = Json { ignoreUnknownKeys = true }
    private val sockets = ConcurrentHashMap<String, WebSocket>()
    private val attempts = ConcurrentHashMap<String, Int>()
    private val main = Handler(Looper.getMainLooper())
    private val prefs by lazy { SettingsStore(this).prefs }
    private var network: ConnectivityManager.NetworkCallback? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        running = true
        NotificationCenter.ensureChannels(this)
        watchNetwork()
        ServiceWatchdog.schedule(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopSelf()
            return START_NOT_STICKY
        }
        NotificationCenter.ensureChannels(this)
        startForegroundNotification("Connecting…")
        connectAll()
        return START_STICKY
    }

    override fun onDestroy() {
        running = false
        network?.let {
            runCatching { getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(it) }
        }
        network = null
        sockets.values.forEach { it.close(1000, "service stopped") }
        sockets.clear()
        main.removeCallbacksAndMessages(null)
        if (!DeviceRepository(this).backgroundNotifications()) {
            ServiceWatchdog.cancel(this)
        }
        super.onDestroy()
    }

    // ---- connections -----------------------------------------------------

    @Synchronized
    private fun connectAll() {
        val repo = DeviceRepository(this)
        val devices = repo.devices().filter { repo.token(it.id).isNotBlank() && repo.deviceEnabled(it.id) }
        val activeDevices = devices.take(MAX_DEVICES)
        devices.drop(MAX_DEVICES).forEach { device ->
            NotificationCenter.postNotice(this, device.id, "", "Device limit",
                "GoMote watches at most $MAX_DEVICES devices. Disable another device in Settings.")
        }
        activeDevices.forEach { device ->
            if (!sockets.containsKey(device.id)) connect(device)
        }
        // close sockets for disabled/removed devices
        sockets.keys.filter { id -> activeDevices.none { it.id == id } }.forEach { id ->
            sockets.remove(id)?.close(1000, "disabled")
        }
        val enabled = activeDevices.size
        startForegroundNotification(if (enabled == 0) "No agents configured" else "Watching $enabled ${if (enabled == 1) "device" else "devices"}")
    }

    @Synchronized
    private fun connect(device: Device) {
        val token = DeviceRepository(this).token(device.id)
        if (token.isBlank()) return

        sockets.remove(device.id)?.close(1000, "reconnect")
        val since = prefs.getLong(seqKey(device.id), 0)
        val request: Request = AgentApi(device, token).eventsRequest(since)

        val ws = http.newWebSocket(request, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                attempts[device.id] = 0
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                val event = runCatching { json.decodeFromString<AgentEvent>(text) }.getOrNull() ?: return
                if (event.seq > 0) {
                    prefs.edit().putLong(seqKey(device.id), event.seq).apply()
                }
                // Open screens react to the event immediately.
                AgentEventBus.publish(event)
                // A fresh install replays the whole ring; old events are
                // noise (and approvals would fail anyway).
                if (isFresh(event)) handle(device, event)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                sockets.remove(device.id, webSocket)
                scheduleReconnect(device)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                sockets.remove(device.id, webSocket)
                scheduleReconnect(device)
            }
        })
        sockets[device.id] = ws
    }

    private fun scheduleReconnect(device: Device) {
        if (!running) return
        val attempt = (attempts[device.id] ?: 0) + 1
        attempts[device.id] = attempt
        val base = min(1_000L shl min(attempt - 1, 6), 60_000L)
        val delay = (base * (0.8 + Random.nextDouble() * 0.4)).toLong()
        main.postDelayed({
            if (running && !sockets.containsKey(device.id)) connect(device)
        }, delay)
    }

    private fun isFresh(event: AgentEvent): Boolean {
        val created = runCatching { Instant.parse(event.createdAt) }.getOrNull() ?: return true
        return Duration.between(created, Instant.now()) < Duration.ofMinutes(10)
    }

    private fun handle(device: Device, event: AgentEvent) {
        when (event.kind) {
            "resolved" -> NotificationCenter.cancelRef(this, event.ref)
            "exited" -> NotificationCenter.cancelSession(this, device.id, event.claudeId)
            "permission", "question", "waiting", "finished", "summary" -> {
                val open = active
                // Never notify for the session the user is looking at.
                if (open != null && open.deviceId == device.id && open.ptyId == event.ptyId) return
                val repo = DeviceRepository(this)
                val now = java.time.LocalTime.now()
                val nowMin = now.hour * 60 + now.minute
                if (event.kind == "finished" && repo.isQuietHoursActive(device.id, nowMin)) return
                NotificationCenter.post(this, device, event)
            }
        }
    }

    // ---- foreground notification ----------------------------------------

    private fun startForegroundNotification(text: String) {
        val notif = NotificationCompat.Builder(this, NotificationCenter.CHANNEL_SERVICE)
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .setContentTitle("GoMote")
            .setContentText(text)
            .setContentIntent(openApp())
            .setOngoing(true)
            .setSilent(true)
            .setOnlyAlertOnce(true)
            .addAction(0, "Stop", stopIntent())
            .build()
        val type = if (Build.VERSION.SDK_INT >= 34) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_REMOTE_MESSAGING
        } else {
            0
        }
        ServiceCompat.startForeground(this, SERVICE_NOTIF, notif, type)
    }

    private fun openApp(): PendingIntent = PendingIntent.getActivity(
        this, 0,
        Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        },
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )

    private fun stopIntent(): PendingIntent = PendingIntent.getService(
        this, 1,
        Intent(this, SessionService::class.java).setAction(ACTION_STOP),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )

    // ---- network ---------------------------------------------------------

    private fun watchNetwork() {
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                main.post {
                    attempts.clear()
                    sockets.keys.toList().forEach { id -> sockets.remove(id)?.cancel() }
                    connectAll()
                }
            }
        }
        network = cb
        runCatching { cm.registerDefaultNetworkCallback(cb) }
    }

    companion object {
        const val ACTION_START = "dev.ocy.gomote.action.START_NOTIFICATIONS"
        const val ACTION_STOP = "dev.ocy.gomote.action.STOP_NOTIFICATIONS"
        private const val SERVICE_NOTIF = 1
        private const val MAX_DEVICES = 3

        @Volatile
        var running: Boolean = false
            private set

        /** Session currently on screen; its events are never notified. */
        @Volatile
        var active: ActiveSession? = null

        fun start(context: Context) {
            val intent = Intent(context, SessionService::class.java).setAction(ACTION_START)
            ContextCompat.startForegroundService(context, intent)
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, SessionService::class.java))
        }

        private fun seqKey(deviceId: String) = "seq_$deviceId"
    }
}

data class ActiveSession(val deviceId: String, val ptyId: String)
