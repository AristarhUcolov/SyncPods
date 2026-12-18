package app.syncpods

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Person
import android.os.Build
import android.os.Bundle
import android.service.notification.NotificationListenerService
import android.service.notification.NotificationListenerService.Ranking
import android.service.notification.NotificationListenerService.RankingMap
import android.service.notification.StatusBarNotification
import androidx.core.app.NotificationCompat
import androidx.core.os.BundleCompat
import app.syncpods.core.mobile.Mobile

/**
 * Sees incoming calls and new messages for Announce Calls, Announce
 * Notifications and head gestures. Notifications are read on the phone
 * only; nothing leaves it. Callbacks run on the main thread.
 */
class AlertListener : NotificationListenerService() {
    /** Keys reported to the core, so only their removal is reported. */
    private val reported = LinkedHashSet<String>()

    override fun onListenerConnected() {
        SyncPodsCore.reportPermissions()
    }

    override fun onListenerDisconnected() {
        ringing = null
        reported.clear()
        SyncPodsCore.reportPermissions()
    }

    override fun onNotificationPosted(sbn: StatusBarNotification, rankingMap: RankingMap?) {
        if (sbn.packageName == packageName) return
        val n = sbn.notification ?: return
        if (n.category == Notification.CATEGORY_CALL) {
            onCall(sbn, n, rankingMap)
            return
        }
        if (!enabled || sbn.isOngoing || n.flags and Notification.FLAG_GROUP_SUMMARY != 0) return
        val ranking = ranking(sbn, rankingMap)
        if (ranking != null && (ranking.importance < NotificationManager.IMPORTANCE_DEFAULT || !ranking.matchesInterruptionFilter())) {
            return // silent, or hidden by Do Not Disturb
        }
        val (title, body) = message(n) ?: return
        report(sbn.key)
        Mobile.onAlert(sbn.key, "message", appName(sbn.packageName), title, body)
    }

    override fun onNotificationRemoved(sbn: StatusBarNotification, rankingMap: RankingMap?) {
        val key = sbn.key
        if (ringing?.key == key) ringing = null
        if (reported.remove(key)) Mobile.onAlertEnded(key)
    }

    /** A call notification: ringing, or (the same one) answered. */
    private fun onCall(sbn: StatusBarNotification, n: Notification, map: RankingMap?) {
        val key = sbn.key
        if (incoming(n)) {
            val extras = n.extras ?: Bundle.EMPTY
            ringing = RingingCall(
                key, sbn.packageName,
                answer = intent(extras, EXTRA_ANSWER_INTENT),
                decline = intent(extras, EXTRA_DECLINE_INTENT) ?: intent(extras, EXTRA_HANG_UP_INTENT),
            )
            // A call silenced by Do Not Disturb is neither announced nor answered by a nod.
            if (enabled && ranking(sbn, map)?.matchesInterruptionFilter() != false) {
                report(key)
                Mobile.onAlert(key, "call", "", caller(n), "")
            }
        } else if (ringing?.key == key) {
            ringing = null
            if (reported.remove(key)) Mobile.onAlertEnded(key)
        }
    }

    private fun report(key: String) {
        reported.remove(key)
        reported.add(key)
        while (reported.size > MAX_REPORTED) reported.remove(reported.first())
    }

    private fun ranking(sbn: StatusBarNotification, map: RankingMap?): Ranking? {
        val ranking = Ranking()
        return if (map != null && map.getRanking(sbn.key, ranking)) ranking else null
    }

    private fun appName(pkg: String): String = try {
        val pm = packageManager
        pm.getApplicationLabel(pm.getApplicationInfo(pkg, 0)).toString()
    } catch (e: Exception) {
        "" // the core then reads the message without the app's name
    }

    companion object {
        private const val MAX_REPORTED = 64

        // Notification.CallStyle extras (Android 12).
        private const val EXTRA_CALL_TYPE = "android.callType"
        private const val EXTRA_CALL_PERSON = "android.callPerson"
        private const val EXTRA_ANSWER_INTENT = "android.answerIntent"
        private const val EXTRA_DECLINE_INTENT = "android.declineIntent"
        private const val EXTRA_HANG_UP_INTENT = "android.hangUpIntent"
        private const val CALL_TYPE_INCOMING = 1

        /** Report alerts to the core: set by the core when a feature needs them. */
        @Volatile
        var enabled = false

        /** The call ringing now, if any. Read by Calls on Go threads. */
        @Volatile
        var ringing: RingingCall? = null
            private set

        private fun incoming(n: Notification): Boolean {
            val extras = n.extras ?: return false
            if (extras.containsKey(EXTRA_CALL_TYPE)) {
                return extras.getInt(EXTRA_CALL_TYPE) == CALL_TYPE_INCOMING
            }
            // Older call notifications: a ringing call takes the full screen,
            // an ongoing one counts its time.
            return n.fullScreenIntent != null && !extras.getBoolean(Notification.EXTRA_SHOW_CHRONOMETER)
        }

        private fun caller(n: Notification): String {
            val extras = n.extras ?: return ""
            if (Build.VERSION.SDK_INT >= 28) {
                val person = BundleCompat.getParcelable(extras, EXTRA_CALL_PERSON, Person::class.java)
                val name = person?.name?.toString()
                if (!name.isNullOrBlank()) return name
            }
            return extras.getCharSequence(Notification.EXTRA_TITLE)?.toString().orEmpty()
        }

        private fun intent(extras: Bundle, key: String): PendingIntent? =
            BundleCompat.getParcelable(extras, key, PendingIntent::class.java)

        /** The sender and text of a new message, or null when it isn't one. */
        private fun message(n: Notification): Pair<String, String>? {
            val style = NotificationCompat.MessagingStyle.extractMessagingStyleFromNotification(n)
            if (style != null) {
                val last = style.messages.lastOrNull() ?: return null
                val sender = last.person ?: return null // the user's own reply
                val me = style.user
                if (sender.key != null && sender.key == me.key) return null
                val name = sender.name?.toString().orEmpty()
                val chat = style.conversationTitle?.toString().orEmpty()
                val title = if (style.isGroupConversation && chat.isNotBlank() && chat != name) "$name, $chat" else name
                return title to last.text?.toString().orEmpty()
            }
            if (n.category != Notification.CATEGORY_MESSAGE) return null
            val extras = n.extras ?: return null
            val title = extras.getCharSequence(Notification.EXTRA_TITLE)?.toString().orEmpty()
            val text = extras.getCharSequence(Notification.EXTRA_BIG_TEXT) ?: extras.getCharSequence(Notification.EXTRA_TEXT)
            val body = text?.toString().orEmpty()
            if (title.isBlank() && body.isBlank()) return null
            return title to body
        }
    }
}

/** A ringing call and, for apps with Android 12 call notifications, its buttons. */
class RingingCall(
    val key: String,
    val packageName: String,
    val answer: PendingIntent?,
    val decline: PendingIntent?,
)
