package dev.ocy.gomote.notify

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context

/**
 * Posts a system notification when the agent signals that Claude
 * finished responding (T11). The agent sends an idle frame over the
 * existing WebSocket when a session stops producing output.
 */
object Notifier {

    private const val CHANNEL_ID = "gomote_sessions"
    private const val NOTIF_ID = 42

    fun ensureChannel(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java)
        val channel = NotificationChannel(
            CHANNEL_ID, "GoMote sessions", NotificationManager.IMPORTANCE_DEFAULT,
        ).apply { description = "Claude finished / idle notifications" }
        nm.createNotificationChannel(channel)
    }

    fun notifyDone(context: Context, title: String, body: String) {
        val nm = context.getSystemService(NotificationManager::class.java)
        val notification = android.app.Notification.Builder(
            context, CHANNEL_ID,
        )
            .setContentTitle(title)
            .setContentText(body)
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .build()
        nm.notify(NOTIF_ID, notification)
    }
}
