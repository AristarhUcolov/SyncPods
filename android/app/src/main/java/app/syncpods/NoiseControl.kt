package app.syncpods

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.util.Log
import android.widget.Toast
import androidx.core.app.NotificationCompat
import app.syncpods.core.mobile.Mobile
import java.util.concurrent.Executors

/**
 * Noise control outside the app: buttons in the ongoing notification and a
 * Quick Settings tile. Both work while the AirPods take commands over their
 * control channel; the status from the core then lists the modes.
 */
object NoiseControl {
    private const val ACTION = "app.syncpods.action.NOISE_MODE"
    private const val EXTRA_MODE = "mode"

    /** The core waits for the AirPods: never call it on the main thread. */
    private val worker = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())

    /** The noise control of the connected AirPods, or null while there's none. */
    fun current(context: Context): AirPodsStatus.Noise? {
        if (!SyncPodsCore.running) return null // the last status is stale
        return AirPodsStatus.parse(Prefs.status(context))?.takeIf { it.device && it.connected }?.noise
    }

    /** Switches the AirPods to a mode; done (a broadcast) finishes when the core answered. */
    fun set(context: Context, mode: String, done: BroadcastReceiver.PendingResult? = null) {
        val app = context.applicationContext
        worker.execute {
            try {
                Mobile.setNoiseMode(mode)
            } catch (e: Exception) {
                Log.w(SyncPodsCore.TAG, "cannot set the noise mode", e)
                main.post { Toast.makeText(app, R.string.noise_failed, Toast.LENGTH_SHORT).show() }
            } finally {
                done?.finish()
            }
        }
    }

    /** The mode after the current one, as a press on the stem goes. */
    fun next(noise: AirPodsStatus.Noise): String {
        val i = noise.modes.indexOfFirst { it.id == noise.mode }
        return noise.modes[(i + 1) % noise.modes.size].id
    }

    /** Buttons for the ongoing notification, the current mode ticked. */
    fun actions(context: Context, noise: AirPodsStatus.Noise): List<NotificationCompat.Action> {
        // A notification shows three buttons at most: Off is the one to leave out.
        val modes = if (noise.modes.size > 3) noise.modes.filter { it.id != "off" } else noise.modes
        return modes.take(3).map { m ->
            val intent = Intent(context, NoiseReceiver::class.java).setAction(ACTION).putExtra(EXTRA_MODE, m.id)
            val pending = PendingIntent.getBroadcast(
                context, m.id.hashCode(), intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val label = if (m.id == noise.mode) "✓ ${m.label}" else m.label
            NotificationCompat.Action.Builder(0, label, pending).build()
        }
    }

    /** Asks the tile to show the latest status. */
    fun updateTile(context: Context) {
        try {
            TileService.requestListeningState(context, ComponentName(context, NoiseTileService::class.java))
        } catch (e: Exception) {
            Log.w(SyncPodsCore.TAG, "cannot update the tile", e)
        }
    }

    fun modeOf(intent: Intent): String? = intent.takeIf { it.action == ACTION }?.getStringExtra(EXTRA_MODE)
}

/** Receives the noise control buttons of the ongoing notification. */
class NoiseReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val mode = NoiseControl.modeOf(intent) ?: return
        NoiseControl.set(context, mode, goAsync())
    }
}

/**
 * The Quick Settings tile: shows the noise control mode, and a tap switches
 * to the next one. Unavailable while the AirPods don't take commands.
 */
class NoiseTileService : TileService() {
    override fun onStartListening() {
        render(NoiseControl.current(this), null)
    }

    override fun onClick() {
        val noise = NoiseControl.current(this) ?: return
        val next = NoiseControl.next(noise)
        render(noise, next) // at once; the status from the core confirms it
        NoiseControl.set(this, next)
    }

    private fun render(noise: AirPodsStatus.Noise?, pending: String?) {
        val tile = qsTile ?: return
        val name = getString(R.string.tile_noise)
        if (noise == null) {
            tile.state = Tile.STATE_UNAVAILABLE
            tile.label = name
            if (Build.VERSION.SDK_INT >= 29) tile.subtitle = getString(R.string.tile_unavailable)
        } else {
            val mode = pending ?: noise.mode
            val label = noise.modes.firstOrNull { it.id == mode }?.label.orEmpty()
            tile.state = if (mode.isEmpty() || mode == "off") Tile.STATE_INACTIVE else Tile.STATE_ACTIVE
            if (Build.VERSION.SDK_INT >= 29) {
                tile.label = name
                tile.subtitle = label
            } else {
                tile.label = label.ifEmpty { name }
            }
        }
        tile.updateTile()
    }
}
