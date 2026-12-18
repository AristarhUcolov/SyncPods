package app.syncpods

import android.Manifest
import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.Context
import android.os.Build
import android.telecom.TelecomManager
import android.util.Log

/** Answers and declines the ringing call (head gestures). Called on Go threads. */
object Calls {
    /** Declining needs TelecomManager.endCall: Android 9 and newer. */
    val supported: Boolean
        get() = Build.VERSION.SDK_INT >= 28

    fun allowed(context: Context): Boolean =
        supported && Permissions.granted(context, Manifest.permission.ANSWER_PHONE_CALLS)

    // acceptRingingCall and endCall are deprecated in favor of InCallService,
    // which only the phone app may use; they still work with ANSWER_PHONE_CALLS.
    @SuppressLint("MissingPermission") // checked by allowed()
    @Suppress("DEPRECATION")
    fun answer(context: Context) {
        check(allowed(context)) { "not allowed to answer calls" }
        val call = AlertListener.ringing
        if (call != null && !isPhoneApp(context, call.packageName) && send(call.answer)) return
        telecom(context).acceptRingingCall()
    }

    @SuppressLint("MissingPermission") // checked by allowed()
    @Suppress("DEPRECATION")
    fun decline(context: Context) {
        check(allowed(context)) { "not allowed to decline calls" }
        val call = AlertListener.ringing
        if (call != null && !isPhoneApp(context, call.packageName) && send(call.decline)) return
        if (Build.VERSION.SDK_INT >= 28) {
            check(telecom(context).endCall()) { "no call to decline" }
        }
    }

    private fun telecom(context: Context): TelecomManager =
        context.getSystemService(TelecomManager::class.java) ?: throw IllegalStateException("no telecom service")

    /**
     * Calls of the phone app are answered through Telecom. Other apps'
     * calls (WhatsApp, Telegram…) may not be known to Telecom: their own
     * Answer and Decline buttons are pressed instead.
     */
    private fun isPhoneApp(context: Context, pkg: String): Boolean {
        val dialer = try {
            context.getSystemService(TelecomManager::class.java)?.defaultDialerPackage
        } catch (e: Exception) {
            null
        }
        return pkg == dialer || pkg == "android" || pkg.startsWith("com.android.") ||
            pkg.contains("dialer") || pkg.contains("incallui") || pkg.contains("telecom")
    }

    private fun send(intent: PendingIntent?): Boolean {
        if (intent == null) return false
        return try {
            intent.send()
            true
        } catch (e: PendingIntent.CanceledException) {
            Log.w(SyncPodsCore.TAG, "the call's button is gone", e)
            false
        }
    }
}
