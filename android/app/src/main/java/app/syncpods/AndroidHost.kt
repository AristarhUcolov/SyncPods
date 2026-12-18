package app.syncpods

import android.content.Context
import android.content.Intent
import android.media.AudioManager
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.util.Log
import android.view.KeyEvent
import app.syncpods.core.mobile.Host
import app.syncpods.core.mobile.Socket
import java.util.Locale
import kotlin.math.roundToInt

/**
 * What the Go core needs from Android. Every method is called from a Go
 * thread, never from the main thread.
 */
class AndroidHost(
    private val context: Context,
    private val monitor: BluetoothMonitor,
) : Host {
    private val audio = context.getSystemService(AudioManager::class.java)
    private val main = Handler(Looper.getMainLooper())

    override fun openAAP(address: String?): Socket =
        AapSocket.open(context, address ?: throw IllegalArgumentException("no address"))

    override fun setScanning(on: Boolean) {
        monitor.setScanning(on)
    }

    override fun isPlaying(): Boolean = audio?.isMusicActive == true

    override fun mediaCommand(cmd: String?) {
        val code = when (cmd) {
            "play" -> KeyEvent.KEYCODE_MEDIA_PLAY
            "pause" -> KeyEvent.KEYCODE_MEDIA_PAUSE
            "playpause" -> KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE
            "next" -> KeyEvent.KEYCODE_MEDIA_NEXT
            "previous" -> KeyEvent.KEYCODE_MEDIA_PREVIOUS
            else -> throw IllegalArgumentException("unknown media command: $cmd")
        }
        val am = audio ?: throw IllegalStateException("no audio service")
        // Delivered to the active media session, like a headset button.
        am.dispatchMediaKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN, code))
        am.dispatchMediaKeyEvent(KeyEvent(KeyEvent.ACTION_UP, code))
    }

    override fun volume(): Double {
        val am = audio ?: return -1.0
        val max = am.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        if (max <= 0) return -1.0
        return am.getStreamVolume(AudioManager.STREAM_MUSIC).toDouble() / max
    }

    override fun setVolume(v: Double) {
        val am = audio ?: throw IllegalStateException("no audio service")
        val max = am.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        am.setStreamVolume(AudioManager.STREAM_MUSIC, (v * max).roundToInt().coerceIn(0, max), 0)
    }

    // Methods without an error result must never throw into Go.
    override fun showNotification(tag: String?, title: String?, body: String?) {
        try {
            Notifications.show(context, tag.orEmpty(), title.orEmpty(), body.orEmpty())
        } catch (e: Exception) {
            Log.w(SyncPodsCore.TAG, "cannot show a notification", e)
        }
    }

    override fun openURL(url: String?) {
        val u = url.orEmpty()
        val intent = when (u) {
            "settings:bluetooth" -> Intent(Settings.ACTION_BLUETOOTH_SETTINGS)
            "settings:sound" -> Intent(Settings.ACTION_SOUND_SETTINGS)
            "settings:accessibility" -> Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)
            "settings:notifications" -> Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
            else -> {
                require(u.startsWith("https://")) { "only https links can be opened" }
                Intent(Intent.ACTION_VIEW, Uri.parse(u))
            }
        }
        context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    override fun showApp(page: String?) {
        val intent = Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra(MainActivity.EXTRA_PAGE, page.orEmpty())
        try {
            context.startActivity(intent)
        } catch (e: Exception) {
            Log.w(SyncPodsCore.TAG, "cannot show the app", e)
        }
    }

    override fun autostart(): Boolean = Prefs.autostart(context)

    override fun setAutostart(on: Boolean) {
        Prefs.setAutostart(context, on)
    }

    override fun language(): String = Locale.getDefault().toLanguageTag()

    override fun quit() {
        main.post {
            context.stopService(Intent(context, SyncPodsService::class.java))
            MainActivity.finishAll()
            Thread { SyncPodsCore.stop() }.start()
        }
    }
}

/** Small persistent settings of the Android shell. */
object Prefs {
    private fun prefs(context: Context) = context.getSharedPreferences("syncpods", Context.MODE_PRIVATE)

    fun autostart(context: Context) = prefs(context).getBoolean("autostart", true)

    fun setAutostart(context: Context, on: Boolean) {
        prefs(context).edit().putBoolean("autostart", on).apply()
    }
}
