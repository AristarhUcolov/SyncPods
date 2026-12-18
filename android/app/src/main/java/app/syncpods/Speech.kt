package app.syncpods

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.util.Log
import java.util.Locale

/**
 * Reads announcements aloud with the phone's text-to-speech engine and
 * lowers the music meanwhile, like Siri announcing a message. Everything
 * runs on the main thread.
 */
object Speech {
    private const val MAX_WAITING = 8
    private const val IDLE_MS = 120_000L

    private val main = Handler(Looper.getMainLooper())
    private val attributes: AudioAttributes = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_ASSISTANT)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
        .build()

    private var tts: TextToSpeech? = null
    private var ready = false
    private var audio: AudioManager? = null
    private var focus: AudioFocusRequest? = null
    private var counter = 0

    /** Text waiting for the engine to start: text to language. */
    private val waiting = ArrayDeque<Pair<String, String>>()

    /** Utterances being spoken; the music stays lowered until none is left. */
    private val active = mutableSetOf<String>()

    /** Frees the engine when nothing was said for a while. */
    private val release = Runnable { if (active.isEmpty() && waiting.isEmpty()) shutdownNow() }

    /** Says text in a language such as "ru". Safe to call from any thread. */
    fun speak(context: Context, text: String, lang: String) {
        if (text.isBlank()) return
        val app = context.applicationContext
        main.post { speakOnMain(app, text, lang) }
    }

    /** Stops speaking and frees the engine (Quit). */
    fun shutdown() {
        main.post { shutdownNow() }
    }

    private fun speakOnMain(context: Context, text: String, lang: String) {
        main.removeCallbacks(release)
        val am = audio ?: context.getSystemService(AudioManager::class.java).also { audio = it }
        val mode = am?.mode ?: AudioManager.MODE_NORMAL
        if (mode == AudioManager.MODE_IN_CALL || mode == AudioManager.MODE_IN_COMMUNICATION) {
            return // never talk over a conversation
        }
        val engine = tts ?: create(context)
        if (!ready) {
            if (waiting.size >= MAX_WAITING) waiting.removeFirst()
            waiting.addLast(text to lang)
            return
        }
        say(engine, text, lang)
    }

    private fun create(context: Context): TextToSpeech {
        lateinit var engine: TextToSpeech
        // The listener may run inside the constructor: post it.
        engine = TextToSpeech(context) { status -> main.post { onInit(engine, status) } }
        engine.setAudioAttributes(attributes)
        engine.setOnUtteranceProgressListener(progress)
        tts = engine
        ready = false
        return engine
    }

    private fun onInit(engine: TextToSpeech, status: Int) {
        if (tts !== engine) return
        if (status != TextToSpeech.SUCCESS) {
            Log.w(SyncPodsCore.TAG, "text-to-speech is unavailable: $status")
            waiting.clear()
            shutdownNow()
            return
        }
        ready = true
        while (waiting.isNotEmpty()) {
            val (text, lang) = waiting.removeFirst()
            say(engine, text, lang)
        }
    }

    private fun say(engine: TextToSpeech, text: String, lang: String) {
        val locale = if (lang.isEmpty()) Locale.getDefault() else Locale.forLanguageTag(lang)
        if (engine.isLanguageAvailable(locale) >= TextToSpeech.LANG_AVAILABLE) {
            engine.setLanguage(locale)
        }
        counter++
        val id = "syncpods-$counter"
        if (active.isEmpty()) requestFocus()
        active.add(id)
        if (engine.speak(text, TextToSpeech.QUEUE_ADD, null, id) != TextToSpeech.SUCCESS) {
            done(id)
        }
    }

    private fun done(id: String?) {
        if (id == null || !active.remove(id)) return
        if (active.isEmpty()) {
            abandonFocus()
            main.removeCallbacks(release)
            main.postDelayed(release, IDLE_MS)
        }
    }

    private fun requestFocus() {
        val am = audio ?: return
        // A ringing phone keeps its focus: the announcement plays over the ringtone.
        if (am.mode == AudioManager.MODE_RINGTONE) return
        val request = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
            .setAudioAttributes(attributes)
            .build()
        if (am.requestAudioFocus(request) == AudioManager.AUDIOFOCUS_REQUEST_GRANTED) focus = request
    }

    private fun abandonFocus() {
        val request = focus ?: return
        focus = null
        audio?.abandonAudioFocusRequest(request)
    }

    private fun shutdownNow() {
        main.removeCallbacks(release)
        waiting.clear()
        active.clear()
        abandonFocus()
        val engine = tts
        tts = null
        ready = false
        try {
            engine?.shutdown()
        } catch (e: Exception) {
            Log.w(SyncPodsCore.TAG, "cannot stop text-to-speech", e)
        }
    }

    private val progress = object : UtteranceProgressListener() {
        override fun onStart(utteranceId: String?) {
        }

        override fun onDone(utteranceId: String?) {
            main.post { done(utteranceId) }
        }

        @Deprecated("Deprecated in Java")
        override fun onError(utteranceId: String?) {
            main.post { done(utteranceId) }
        }

        override fun onStop(utteranceId: String?, interrupted: Boolean) {
            main.post { done(utteranceId) }
        }
    }
}
