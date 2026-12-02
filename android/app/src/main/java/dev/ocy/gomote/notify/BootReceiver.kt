package dev.ocy.gomote.notify

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import dev.ocy.gomote.data.DeviceRepository

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        if (DeviceRepository(context).backgroundNotifications()) {
            SessionService.start(context)
        }
    }
}
