package dev.ocy.gomote.notify

import androidx.core.app.RemoteInput
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationManagerCompat
import dev.ocy.gomote.model.AgentEvent
import dev.ocy.gomote.data.ApiException
import dev.ocy.gomote.data.DeviceRepository

/**
 * Handles the notification buttons: Allow (Enter), Deny (Esc) and Reply.
 * Runs off the main thread; the notification is dismissed only after the
 * agent accepted the action.
 */
class EventActionReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        val deviceId = intent.getStringExtra(EXTRA_DEVICE).orEmpty()
        val ptyId = intent.getStringExtra(EXTRA_PTY).orEmpty()
        val eventId = intent.getStringExtra(EXTRA_EVENT).orEmpty()
        val notifId = intent.getIntExtra(EXTRA_NOTIF, 0)
        if (deviceId.isEmpty() || ptyId.isEmpty()) return

        val pending = goAsync()
        val app = context.applicationContext
        Thread {
            try {
                val api = DeviceRepository.api(app, deviceId)
                when (action) {
                    ACTION_ALLOW -> api.approve(ptyId, eventId, allow = true)
                    ACTION_DENY -> api.approve(ptyId, eventId, allow = false)
                    ACTION_REPLY -> {
                        val text = RemoteInput.getResultsFromIntent(intent)
                            ?.getCharSequence(REPLY_KEY)
                            ?.toString()
                            ?.trim()
                        if (!text.isNullOrEmpty()) {
                            api.sendInput(ptyId, text, eventId.ifEmpty { null })
                        }
                    }
                }
                NotificationManagerCompat.from(app).cancel(notifId)
            } catch (e: ApiException) {
                if (e.code == 409) {
                    // The prompt moved on: answering from the shade is no
                    // longer safe, so hand the user the terminal instead.
                    NotificationCenter.postNotice(
                        app,
                        deviceId,
                        ptyId,
                        "Answer in the terminal",
                        "The prompt changed before your answer arrived.",
                        replaceId = notifId,
                    )
                } else {
                    NotificationCenter.postNotice(
                        app,
                        deviceId,
                        ptyId,
                        "GoMote could not answer",
                        "Agent returned HTTP ${e.code}. Tap to open the session.",
                        replaceId = notifId,
                    )
                }
            } catch (e: Exception) {
                NotificationCenter.postNotice(
                    app,
                    deviceId,
                    ptyId,
                    "Agent unreachable",
                    e.message ?: "Could not reach the agent. Tap to open the session.",
                    replaceId = notifId,
                )
            } finally {
                pending.finish()
            }
        }.start()
    }

    companion object {
        const val ACTION_ALLOW = "dev.ocy.gomote.action.ALLOW"
        const val ACTION_DENY = "dev.ocy.gomote.action.DENY"
        const val ACTION_REPLY = "dev.ocy.gomote.action.REPLY"
        const val REPLY_KEY = "gomote_reply"

        private const val EXTRA_DEVICE = "device_id"
        private const val EXTRA_PTY = "pty_id"
        private const val EXTRA_EVENT = "event_id"
        private const val EXTRA_NOTIF = "notif_id"

        fun intent(
            context: Context,
            action: String,
            deviceId: String,
            event: AgentEvent,
            notifId: Int,
        ): Intent = Intent(context, EventActionReceiver::class.java).apply {
            this.action = action
            putExtra(EXTRA_DEVICE, deviceId)
            putExtra(EXTRA_PTY, event.ptyId)
            putExtra(EXTRA_EVENT, event.id)
            putExtra(EXTRA_NOTIF, notifId)
        }
    }
}
