package app.syncpods

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.util.Log
import android.view.View
import android.widget.RemoteViews
import org.json.JSONException
import org.json.JSONObject

/**
 * Home screen widget with the battery of each AirPod and the case, like
 * the iPhone's Batteries widget. It shows the last status the core sent.
 */
class BatteryWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, appWidgetIds: IntArray) {
        manager.updateAppWidget(appWidgetIds, render(context))
    }

    companion object {
        /** At or below this level a ring turns red, as on the iPhone. */
        private const val LOW = 20

        /** The views of one battery: a green and a red ring, the level and the name. */
        private class Slot(val root: Int, val ring: Int, val ringLow: Int, val level: Int, val label: Int)

        private val slots = arrayOf(
            Slot(R.id.slot0, R.id.ring0, R.id.ring0_low, R.id.level0, R.id.label0),
            Slot(R.id.slot1, R.id.ring1, R.id.ring1_low, R.id.level1, R.id.label1),
            Slot(R.id.slot2, R.id.ring2, R.id.ring2_low, R.id.level2, R.id.label2),
        )

        /** Redraws every SyncPods widget. Call on the main thread. */
        fun updateAll(context: Context) {
            try {
                val manager = AppWidgetManager.getInstance(context) ?: return
                val ids = manager.getAppWidgetIds(ComponentName(context, BatteryWidget::class.java))
                if (ids != null && ids.isNotEmpty()) manager.updateAppWidget(ids, render(context))
            } catch (e: Exception) {
                Log.w(SyncPodsCore.TAG, "cannot update the widget", e)
            }
        }

        private fun render(context: Context): RemoteViews {
            val views = RemoteViews(context.packageName, R.layout.widget_battery)
            views.setOnClickPendingIntent(R.id.widget_root, Notifications.openAppIntent(context))

            val status = AirPodsStatus.parse(Prefs.status(context))
            val pods = status?.takeIf { it.device }
            val parts = pods?.parts?.take(slots.size).orEmpty()
            val message = when {
                status == null -> context.getString(R.string.widget_off)
                pods == null -> status.title // "No AirPods"
                else -> pods.text
            }
            views.setTextViewText(R.id.widget_title, pods?.title ?: context.getString(R.string.app_name))
            views.setTextViewText(R.id.widget_message, message)
            views.setViewVisibility(R.id.widget_message, if (parts.isEmpty()) View.VISIBLE else View.GONE)
            views.setViewVisibility(R.id.widget_rings, if (parts.isEmpty()) View.GONE else View.VISIBLE)

            for ((i, slot) in slots.withIndex()) {
                val part = parts.getOrNull(i)
                if (part == null) {
                    views.setViewVisibility(slot.root, View.GONE)
                    continue
                }
                val level = part.level.coerceIn(0, 100)
                val low = level <= LOW && !part.charging
                views.setViewVisibility(slot.root, View.VISIBLE)
                views.setViewVisibility(slot.ring, if (low) View.GONE else View.VISIBLE)
                views.setViewVisibility(slot.ringLow, if (low) View.VISIBLE else View.GONE)
                views.setProgressBar(if (low) slot.ringLow else slot.ring, 100, level, false)
                views.setTextViewText(slot.level, "$level%")
                views.setTextViewText(slot.label, if (part.charging) "⚡ ${part.label}" else part.label)
            }
            return views
        }
    }
}

/** The AirPods status the Go core sends to Host.updateStatus. */
class AirPodsStatus(
    val device: Boolean,
    val connected: Boolean,
    val title: String,
    val text: String,
    val parts: List<Part>,
    /** Noise control, while the AirPods take commands. */
    val noise: Noise?,
) {
    class Part(val label: String, val level: Int, val charging: Boolean)

    /** The current listening mode ("" until known) and the modes to choose from. */
    class Noise(val mode: String, val modes: List<Mode>)

    class Mode(val id: String, val label: String)

    companion object {
        /** Null for an empty or broken status (SyncPods isn't running). */
        fun parse(json: String): AirPodsStatus? {
            if (json.isEmpty()) return null
            return try {
                val o = JSONObject(json)
                val list = o.optJSONArray("parts")
                val parts = mutableListOf<Part>()
                if (list != null) {
                    for (i in 0 until list.length()) {
                        val p = list.optJSONObject(i) ?: continue
                        parts.add(Part(p.optString("label"), p.optInt("level", -1), p.optBoolean("charging")))
                    }
                }
                AirPodsStatus(
                    device = o.optBoolean("device"),
                    connected = o.optBoolean("connected"),
                    title = o.optString("title"),
                    text = o.optString("text"),
                    parts = parts,
                    noise = o.optJSONObject("noise")?.let { parseNoise(it) },
                )
            } catch (e: JSONException) {
                null
            }
        }

        private fun parseNoise(o: JSONObject): Noise? {
            val list = o.optJSONArray("modes") ?: return null
            val modes = mutableListOf<Mode>()
            for (i in 0 until list.length()) {
                val m = list.optJSONObject(i) ?: continue
                val id = m.optString("id")
                if (id.isNotEmpty()) modes.add(Mode(id, m.optString("label", id)))
            }
            return if (modes.size >= 2) Noise(o.optString("mode"), modes) else null
        }
    }
}
