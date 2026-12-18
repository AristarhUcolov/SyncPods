package app.syncpods

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat

/**
 * Keeps SyncPods running in the background (battery, ear detection,
 * automatic pause, case-open card) with a quiet ongoing notification.
 */
class SyncPodsService : Service() {
    override fun onCreate() {
        super.onCreate()
        Notifications.createChannels(this)
        val notification = NotificationCompat.Builder(this, Notifications.CH_SERVICE)
            .setSmallIcon(R.drawable.ic_stat_syncpods)
            .setContentTitle(getString(R.string.service_title))
            .setContentText(getString(R.string.service_text))
            .setContentIntent(Notifications.openAppIntent(this))
            .setOngoing(true)
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .build()
        try {
            val type = if (Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE else 0
            ServiceCompat.startForeground(this, Notifications.SERVICE_ID, notification, type)
        } catch (e: Exception) {
            // Missing Bluetooth permission (Android 14+ checks it here).
            Log.w(SyncPodsCore.TAG, "cannot run in the foreground", e)
            stopSelf()
            return
        }
        if (!SyncPodsCore.start(this)) stopSelf()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        fun start(context: Context) {
            try {
                ContextCompat.startForegroundService(context, Intent(context, SyncPodsService::class.java))
            } catch (e: Exception) {
                Log.w(SyncPodsCore.TAG, "cannot start the service", e)
            }
        }
    }
}
