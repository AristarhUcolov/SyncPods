package app.syncpods

import android.Manifest
import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat

object Notifications {
    const val CH_SERVICE = "service"
    const val CH_POPUP = "popup"
    const val CH_ALERTS = "alerts"
    const val SERVICE_ID = 1
    private const val ID = 2

    fun createChannels(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return
        nm.createNotificationChannels(
            listOf(
                NotificationChannel(CH_SERVICE, context.getString(R.string.channel_service), NotificationManager.IMPORTANCE_MIN)
                    .apply { setShowBadge(false) },
                NotificationChannel(CH_POPUP, context.getString(R.string.channel_popup), NotificationManager.IMPORTANCE_HIGH),
                NotificationChannel(CH_ALERTS, context.getString(R.string.channel_alerts), NotificationManager.IMPORTANCE_DEFAULT),
            ),
        )
    }

    fun openAppIntent(context: Context): PendingIntent = PendingIntent.getActivity(
        context, 0,
        Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )

    private fun canPost(context: Context) = Build.VERSION.SDK_INT < 33 ||
        ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

    /** The ongoing notification of the service: the AirPods and their battery. */
    fun service(context: Context): Notification {
        val pods = AirPodsStatus.parse(Prefs.status(context))?.takeIf { it.device }
        val title = pods?.title ?: context.getString(R.string.service_title)
        val text = pods?.text ?: context.getString(R.string.service_text)
        val builder = NotificationCompat.Builder(context, CH_SERVICE)
            .setSmallIcon(R.drawable.ic_stat_syncpods)
            .setContentTitle(title)
            .setContentText(text)
            .setContentIntent(openAppIntent(context))
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
        // Noise control buttons while the AirPods take commands.
        val noise = pods?.noise
        if (pods != null && pods.connected && noise != null) {
            for (action in NoiseControl.actions(context, noise)) builder.addAction(action)
        }
        return builder.build()
    }

    @SuppressLint("MissingPermission") // checked by canPost
    fun updateService(context: Context) {
        if (!canPost(context)) return
        NotificationManagerCompat.from(context).notify(SERVICE_ID, service(context))
    }

    /**
     * Shows an engine notification. "connected" and "popup" (AirPods
     * nearby, battery card) are heads-up, like the iPhone card.
     */
    @SuppressLint("MissingPermission") // checked by canPost
    fun show(context: Context, tag: String, title: String, body: String) {
        if (!canPost(context)) return
        createChannels(context)
        val headsUp = tag == "popup" || tag == "connected"
        val builder = NotificationCompat.Builder(context, if (headsUp) CH_POPUP else CH_ALERTS)
            .setSmallIcon(R.drawable.ic_stat_syncpods)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setContentIntent(openAppIntent(context))
            .setAutoCancel(true)
            .setCategory(NotificationCompat.CATEGORY_STATUS)
        if (headsUp) {
            builder.setPriority(NotificationCompat.PRIORITY_HIGH).setTimeoutAfter(15_000)
        }
        NotificationManagerCompat.from(context).notify(tag, ID, builder.build())
    }
}

object Permissions {
    /** Runtime permissions SyncPods asks for. */
    fun required(): List<String> = buildList {
        if (Build.VERSION.SDK_INT >= 31) {
            add(Manifest.permission.BLUETOOTH_SCAN)
            add(Manifest.permission.BLUETOOTH_CONNECT)
        } else {
            add(Manifest.permission.ACCESS_FINE_LOCATION) // BLE scans before Android 12
        }
        if (Build.VERSION.SDK_INT >= 33) add(Manifest.permission.POST_NOTIFICATIONS)
    }

    fun missing(context: Context): List<String> = required().filter { !granted(context, it) }

    fun granted(context: Context, permission: String) =
        ContextCompat.checkSelfPermission(context, permission) == PackageManager.PERMISSION_GRANTED

    fun canConnect(context: Context) =
        Build.VERSION.SDK_INT < 31 || granted(context, Manifest.permission.BLUETOOTH_CONNECT)

    fun canScan(context: Context) = if (Build.VERSION.SDK_INT >= 31) {
        granted(context, Manifest.permission.BLUETOOTH_SCAN)
    } else {
        granted(context, Manifest.permission.ACCESS_FINE_LOCATION)
    }

    /** The user let SyncPods see notifications (Announce, head gestures for calls). */
    fun notificationAccess(context: Context) =
        NotificationManagerCompat.getEnabledListenerPackages(context).contains(context.packageName)
}
