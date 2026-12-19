package app.syncpods

import android.content.Context
import android.util.Log
import app.syncpods.core.mobile.Mobile

/**
 * Owns the Go core (engine, local server, web UI) and the Bluetooth
 * monitor. Both live as long as the process: the activity shows the UI,
 * the foreground service keeps the process alive in the background.
 */
object SyncPodsCore {
    const val TAG = "SyncPods"

    @Volatile
    private var monitor: BluetoothMonitor? = null

    @Volatile
    private var appContext: Context? = null

    @Volatile
    private var foreground = false

    /** Starts the core once. Returns false when it could not start. */
    @Synchronized
    fun start(context: Context): Boolean {
        if (monitor != null) return true
        val app = context.applicationContext
        HiddenApi.exempt() // before the monitor looks up BluetoothDevice.isConnected
        val m = BluetoothMonitor(app)
        return try {
            Mobile.start(AndroidHost(app, m), app.filesDir.absolutePath)
            m.start()
            m.setForeground(foreground)
            appContext = app
            monitor = m
            reportPermissions()
            true
        } catch (e: Exception) {
            Log.e(TAG, "cannot start the core", e)
            false
        }
    }

    @Synchronized
    fun stop() {
        val m = monitor ?: return
        monitor = null
        m.stop()
        Mobile.stop()
    }

    /** The core runs in this process (the last status in Prefs may be older). */
    val running: Boolean get() = monitor != null

    /** The authenticated UI address, or "" while the core is not running. */
    fun pageUrl(): String = Mobile.pageURL()

    /** The app's window is on screen (the BLE scan runs faster then). */
    fun setForeground(on: Boolean) {
        foreground = on
        monitor?.setForeground(on)
    }

    /** Call after runtime permissions changed. */
    fun refresh() {
        monitor?.refresh()
        reportPermissions()
    }

    /** Tells the core whether it may read notifications and answer calls. */
    fun reportPermissions() {
        val context = appContext ?: return
        if (monitor == null) return
        Mobile.onPermissions(Permissions.notificationAccess(context), Calls.supported, Calls.allowed(context))
    }
}
