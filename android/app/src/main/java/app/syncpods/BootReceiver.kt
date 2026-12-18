package app.syncpods

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Starts SyncPods with the phone (and after an update) when enabled. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED -> {
                if (Prefs.autostart(context) && Permissions.canConnect(context)) {
                    SyncPodsService.start(context)
                }
            }
        }
    }
}
