package app.syncpods

import android.Manifest
import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import android.provider.Settings
import android.view.Gravity
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.webkit.JavascriptInterface
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import org.json.JSONObject
import java.lang.ref.WeakReference

/** Shows the SyncPods web UI, served by the Go core on 127.0.0.1. */
class MainActivity : ComponentActivity() {
    private lateinit var root: FrameLayout
    private lateinit var web: WebView

    /** The page to open once the UI loads ("" = keep the default). */
    private var page = ""
    private var requested = false
    private var micRequest: PermissionRequest? = null

    private val askPermissions =
        registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { start() }

    private val askCalls =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { SyncPodsCore.refresh() }

    private val askMicrophone =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
            val request = micRequest ?: return@registerForActivityResult
            micRequest = null
            if (granted) request.grant(arrayOf(PermissionRequest.RESOURCE_AUDIO_CAPTURE)) else request.deny()
        }

    /** Back walks the UI's history first; enabled only when there is some. */
    private val back = object : OnBackPressedCallback(false) {
        override fun handleOnBackPressed() = web.goBack()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        current = WeakReference(this)

        root = FrameLayout(this)
        web = WebView(this)
        root.addView(web, MATCH_PARENT, MATCH_PARENT)
        setContentView(root)
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            v.setPadding(bars.left, bars.top, bars.right, maxOf(bars.bottom, ime.bottom))
            WindowInsetsCompat.CONSUMED
        }
        setUpWebView()
        onBackPressedDispatcher.addCallback(this, back)

        page = savedInstanceState?.getString(STATE_PAGE) ?: intent.getStringExtra(EXTRA_PAGE).orEmpty()
        val missing = Permissions.missing(this)
        if (missing.isNotEmpty() && savedInstanceState == null) {
            askPermissions.launch(missing.toTypedArray())
        } else {
            start()
        }
    }

    override fun onResume() {
        super.onResume()
        SyncPodsCore.setForeground(true) // before refresh(), which may start the scan
        SyncPodsCore.refresh() // permissions may have changed in the system settings
    }

    override fun onPause() {
        SyncPodsCore.setForeground(false)
        super.onPause()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        val p = intent.getStringExtra(EXTRA_PAGE) ?: return
        if (!requested) {
            page = p
        } else if (p.isNotEmpty()) {
            web.evaluateJavascript("location.hash = ${JSONObject.quote("#/$p")}", null)
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        val shown = web.url?.let { Uri.parse(it).fragment }?.removePrefix("/")
        outState.putString(STATE_PAGE, shown ?: page)
    }

    override fun onDestroy() {
        micRequest?.deny()
        micRequest = null
        if (current?.get() === this) current = null
        root.removeAllViews()
        web.destroy()
        super.onDestroy()
    }

    private fun start() {
        if (requested || isFinishing || isDestroyed) return
        if (!SyncPodsCore.start(this)) {
            showError()
            return
        }
        SyncPodsCore.refresh()
        SyncPodsService.start(this)
        val url = SyncPodsCore.pageUrl()
        if (url.isEmpty()) {
            showError()
            return
        }
        requested = true
        web.loadUrl(if (page.isEmpty()) url else url + "#/" + Uri.encode(page))
    }

    private fun showError() {
        root.removeAllViews()
        root.addView(
            TextView(this).apply {
                setText(R.string.start_failed)
                gravity = Gravity.CENTER
                textSize = 17f
            },
            MATCH_PARENT, MATCH_PARENT,
        )
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun setUpWebView() {
        if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0) {
            WebView.setWebContentsDebuggingEnabled(true)
        }
        web.setBackgroundColor(Color.TRANSPARENT) // the window background until the page paints
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            textZoom = 100
            mediaPlaybackRequiresUserGesture = false // test sounds, Live Listen
            setSupportZoom(false)
        }
        web.addJavascriptInterface(Bridge(), "SyncPodsAndroid")
        web.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                if (isLocal(request.url)) return false
                openExternal(request.url)
                return true
            }

            override fun doUpdateVisitedHistory(view: WebView, url: String?, isReload: Boolean) {
                back.isEnabled = view.canGoBack()
            }

            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                // The page's renderer crashed or was killed for memory: start over.
                recreate()
                return true
            }
        }
        web.webChromeClient = object : WebChromeClient() {
            override fun onPermissionRequest(request: PermissionRequest) {
                runOnUiThread { onWebPermission(request) }
            }

            override fun onPermissionRequestCanceled(request: PermissionRequest) {
                if (micRequest === request) micRequest = null
            }
        }
    }

    /** Only the microphone (Live Listen), only for our own page. */
    private fun onWebPermission(request: PermissionRequest) {
        val wanted = PermissionRequest.RESOURCE_AUDIO_CAPTURE
        if (!isLocal(request.origin) || wanted !in request.resources) {
            request.deny()
            return
        }
        if (Permissions.granted(this, Manifest.permission.RECORD_AUDIO)) {
            request.grant(arrayOf(wanted))
            return
        }
        micRequest?.deny()
        micRequest = request
        askMicrophone.launch(Manifest.permission.RECORD_AUDIO)
    }

    /** A permission the page asked for ("calls": answer calls by a nod). */
    private fun onPagePermission(kind: String) {
        if (kind != "calls") return
        val permission = Manifest.permission.ANSWER_PHONE_CALLS
        when {
            Permissions.granted(this, permission) -> SyncPodsCore.refresh()
            // Denied for good: only the app's settings can allow it now.
            Prefs.asked(this, permission) && !shouldShowRequestPermissionRationale(permission) -> openAppSettings()
            else -> {
                Prefs.setAsked(this, permission)
                askCalls.launch(permission)
            }
        }
    }

    private fun openAppSettings() {
        try {
            startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))
        } catch (e: ActivityNotFoundException) {
        }
    }

    private fun isLocal(uri: Uri?) = uri?.scheme == "http" && uri.host == "127.0.0.1"

    private fun openExternal(uri: Uri) {
        if (uri.scheme != "https" && uri.scheme != "mailto") return
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri).addCategory(Intent.CATEGORY_BROWSABLE))
        } catch (e: ActivityNotFoundException) {
        }
    }

    private fun applyTheme(dark: Boolean) {
        root.setBackgroundColor(if (dark) 0xFF111113.toInt() else 0xFFF5F5F7.toInt())
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = !dark
            isAppearanceLightNavigationBars = !dark
        }
    }

    /** Called by the page (app.js) on a JavaBridge thread. */
    private inner class Bridge {
        @JavascriptInterface
        fun setTheme(theme: String?) {
            val dark = theme == "dark"
            runOnUiThread { if (!isDestroyed) applyTheme(dark) }
        }

        @JavascriptInterface
        fun requestPermission(kind: String?) {
            val k = kind.orEmpty()
            runOnUiThread { if (!isDestroyed) onPagePermission(k) }
        }
    }

    companion object {
        const val EXTRA_PAGE = "app.syncpods.PAGE"
        private const val STATE_PAGE = "page"
        private var current: WeakReference<MainActivity>? = null

        /** Closes the UI (Quit). */
        fun finishAll() {
            current?.get()?.finish()
        }
    }
}
