package dev.ocy.gomote.notify

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.graphics.drawable.IconCompat
import android.net.Uri
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import dev.ocy.gomote.MainActivity
import dev.ocy.gomote.model.AgentEvent
import dev.ocy.gomote.data.Device
import dev.ocy.gomote.data.DeviceRepository

/**
 * System notifications for agent events: permission prompts, questions and
 * finished turns. One notification per (device, claude session, kind), so a
 * newer event replaces the older one instead of stacking.
 */
object NotificationCenter {

    const val CHANNEL_QUESTIONS = "gomote_questions"
    const val CHANNEL_FINISHED = "gomote_finished"
    const val CHANNEL_SERVICE = "gomote_service"

    private val postedByEvent = HashMap<String, Int>() // event id -> notif id
    private val postedByKey = HashMap<String, Int>()   // device|claude|kind -> notif id

    fun ensureChannels(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(
                CHANNEL_QUESTIONS, "Claude questions", NotificationManager.IMPORTANCE_HIGH,
            ).apply {
                description = "Claude needs permission or an answer"
                enableVibration(true)
            },
        )
        nm.createNotificationChannel(
            NotificationChannel(
                CHANNEL_FINISHED, "Claude finished", NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = "Claude finished a turn"
                setSound(null, null)
                enableVibration(false)
            },
        )
        nm.createNotificationChannel(
            NotificationChannel(
                CHANNEL_SERVICE, "GoMote connection", NotificationManager.IMPORTANCE_MIN,
            ).apply { description = "Keeps background notifications working" },
        )
    }

    /** Posts one event; ignores kinds the phone does not surface. */
    fun post(context: Context, device: Device, event: AgentEvent) {
        if (!canNotify(context)) return
        val urgent = event.kind == "permission" || event.kind == "question" || event.kind == "waiting"
        if (!urgent && event.kind != "finished" && event.kind != "summary") return

        val key = "${device.id}|${event.claudeId}|${event.kind}"
        val id = synchronized(this) {
            postedByKey[key] ?: stableId(key).also { postedByKey[key] = it }
        }

        val title = if (event.title.isNotBlank()) {
            "${device.displayName} · ${event.title}"
        } else {
            device.displayName
        }
        val body = event.body.ifBlank {
            if (event.kind == "finished") "Claude finished" else "Claude needs you"
        }
        val detail = buildString {
            append(body)
            if (event.filesChanged > 0 || event.diffStat.isNotBlank()) {
                append("\n")
                append("${event.filesChanged} files, +${event.insertions} -${event.deletions}")
                if (event.diffStat.isNotBlank()) {
                    append("\n")
                    append(event.diffStat)
                }
            }
            if (event.command.isNotBlank()) {
                append("\n\n$ ")
                append(event.command)
            }
        }

        val builder = NotificationCompat.Builder(
            context,
            if (urgent) CHANNEL_QUESTIONS else CHANNEL_FINISHED,
        )
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(detail))
            .setContentIntent(openIntent(context, device.id, event.ptyId, id))
            .setAutoCancel(true)
            .setOnlyAlertOnce(event.kind == "finished" || event.kind == "summary")
            .setCategory(
                if (urgent) NotificationCompat.CATEGORY_REMINDER
                else NotificationCompat.CATEGORY_PROGRESS,
            )
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setGroup("gomote_${device.id}")
        if (event.kind == "summary") {
            builder.setGroupSummary(true)
        }

        if (urgent && event.ptyId.isNotEmpty()) {
            if (event.kind == "permission") {
                builder.addAction(action(context, device.id, event, id, true))
                builder.addAction(action(context, device.id, event, id, false))
            }
            if (event.kind != "waiting") {
                builder.addAction(replyAction(context, device.id, event, id))
            }
        }

        try {
            NotificationManagerCompat.from(context).notify(id, builder.build())
        } catch (e: SecurityException) {
            return
        }

        synchronized(this) {
            postedByEvent[event.id] = id
            postedByEvent.entries.removeAll { it.value == id && it.key != event.id }
        }
    }

    /** A `resolved` event dismisses the notification another device answered. */
    fun cancelRef(context: Context, ref: String) {
        if (ref.isEmpty()) return
        val id = synchronized(this) {
            val id = postedByEvent.remove(ref) ?: return
            postedByEvent.entries.removeAll { it.value == id }
            postedByKey.entries.removeAll { it.value == id }
            id
        }
        NotificationManagerCompat.from(context).cancel(id)
    }

    /** The PTY exited: drop anything still showing for that session. */
    fun cancelSession(context: Context, deviceId: String, claudeId: String) {
        if (claudeId.isEmpty()) return
        val ids = synchronized(this) {
            val prefix = "$deviceId|$claudeId|"
            val ids = postedByKey.filterKeys { it.startsWith(prefix) }.values.toSet()
            postedByKey.entries.removeAll { it.key.startsWith(prefix) }
            postedByEvent.entries.removeAll { it.value in ids }
            ids
        }
        ids.forEach { NotificationManagerCompat.from(context).cancel(it) }
    }

    /**
     * Replaces an action notification with a tap-to-open one. Used when the
     * agent refuses an approval (409) or cannot be reached.
     */
    fun postNotice(
        context: Context,
        deviceId: String,
        ptyId: String,
        title: String,
        text: String,
        replaceId: Int = 0,
    ) {
        if (!canNotify(context)) return
        val id = replaceId.takeIf { it != 0 } ?: stableId("notice|$deviceId|$ptyId")
        val notif = NotificationCompat.Builder(context, CHANNEL_FINISHED)
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .setContentTitle(title)
            .setContentText(text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(text))
            .setContentIntent(openIntent(context, deviceId, ptyId, id))
            .setAutoCancel(true)
            .setOnlyAlertOnce(true)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .build()
        NotificationManagerCompat.from(context).notify(id, notif)
    }

    private fun action(
        context: Context,
        deviceId: String,
        event: AgentEvent,
        notifId: Int,
        allow: Boolean,
    ): NotificationCompat.Action {
        val actionName = if (allow) EventActionReceiver.ACTION_ALLOW else EventActionReceiver.ACTION_DENY
        val intent = EventActionReceiver.intent(context, actionName, deviceId, event, notifId)
        val repo = DeviceRepository(context)
        val needsUnlock = event.kind == "permission" && repo.unlockForApprovals()
        val pi = if (needsUnlock) {
            PendingIntent.getActivity(
                context, notifId + if (allow) 1 else 2,
                ApprovalUnlockActivity.wrap(context, intent),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
        } else {
            PendingIntent.getBroadcast(
                context, notifId + if (allow) 1 else 2, intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
        }
        val icon = IconCompat.createWithResource(context, if (allow) android.R.drawable.checkbox_on_background else android.R.drawable.ic_menu_close_clear_cancel)
        val builder = NotificationCompat.Action.Builder(icon, if (allow) "Allow" else "Deny", pi)
        if (needsUnlock) builder.setAuthenticationRequired(true)
        return builder.build()
    }

    private fun replyAction(
        context: Context,
        deviceId: String,
        event: AgentEvent,
        notifId: Int,
    ): NotificationCompat.Action {
        val intent = EventActionReceiver.intent(
            context, EventActionReceiver.ACTION_REPLY, deviceId, event, notifId,
        )
        val pi = PendingIntent.getBroadcast(
            context, notifId + 3, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
        )
        val input = androidx.core.app.RemoteInput.Builder(EventActionReceiver.REPLY_KEY)
            .setLabel("Reply to Claude")
            .build()
        val icon = IconCompat.createWithResource(context, android.R.drawable.ic_menu_send)
        return NotificationCompat.Action.Builder(icon, "Reply", pi)
            .addRemoteInput(input)
            .build()
    }

    private fun openIntent(context: Context, deviceId: String, ptyId: String, id: Int): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            if (ptyId.isNotEmpty()) data = Uri.parse("gomote://session/$deviceId/$ptyId")
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context, id, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun canNotify(context: Context): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            return false
        }
        return NotificationManagerCompat.from(context).areNotificationsEnabled()
    }

    // Offset keeps app notification ids away from the service's own (1).
    private fun stableId(key: String): Int = 1000 + (key.hashCode() and 0x3fffffff).coerceAtLeast(1)
}
