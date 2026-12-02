package dev.ocy.gomote.notify

import android.content.Context
import android.os.PowerManager
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import dev.ocy.gomote.data.DeviceRepository
import java.util.concurrent.TimeUnit

/** Restarts SessionService when background notifications are enabled but service is gone. */
class ServiceWatchdog(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        val repo = DeviceRepository(applicationContext)
        if (repo.backgroundNotifications() && !SessionService.running) {
            SessionService.start(applicationContext)
        }
        return Result.success()
    }

    companion object {
        private const val WORK = "gomote_service_watchdog"

        fun schedule(context: Context) {
            val req = PeriodicWorkRequestBuilder<ServiceWatchdog>(15, TimeUnit.MINUTES)
                .setConstraints(Constraints.Builder().build())
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                WORK, ExistingPeriodicWorkPolicy.UPDATE, req,
            )
        }

        fun cancel(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(WORK)
        }

        fun isIgnoringBatteryOptimizations(context: Context): Boolean {
            val pm = context.getSystemService(PowerManager::class.java)
            return pm.isIgnoringBatteryOptimizations(context.packageName)
        }
    }
}
