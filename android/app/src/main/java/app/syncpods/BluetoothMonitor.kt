package app.syncpods

import android.annotation.SuppressLint
import android.bluetooth.BluetoothA2dp
import android.bluetooth.BluetoothAdapter
import android.bluetooth.BluetoothClass
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothHeadset
import android.bluetooth.BluetoothManager
import android.bluetooth.BluetoothProfile
import android.bluetooth.le.ScanCallback
import android.bluetooth.le.ScanFilter
import android.bluetooth.le.ScanResult
import android.bluetooth.le.ScanSettings
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.location.LocationManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.ParcelUuid
import android.os.Parcelable
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import androidx.core.content.ContextCompat
import androidx.core.location.LocationManagerCompat
import app.syncpods.core.mobile.Mobile

/**
 * Reports the adapter, bonded headphones and Apple BLE advertisements to
 * the Go core. Everything runs on the main thread.
 */
@SuppressLint("MissingPermission") // every call is guarded by Permissions
class BluetoothMonitor(private val context: Context) {
    private val main = Handler(Looper.getMainLooper())
    private val manager = context.getSystemService(BluetoothManager::class.java)
    private val adapter: BluetoothAdapter? get() = manager?.adapter

    private val aclConnected = mutableSetOf<String>()
    private val reported = mutableMapOf<String, Reported>()
    private val profiles = mutableMapOf<Int, BluetoothProfile>()
    private var receiverRegistered = false

    fun start() {
        main.post(::startOnMain)
    }

    fun stop() {
        main.post(::stopOnMain)
    }

    /** Runtime permissions may have been granted meanwhile. */
    fun refresh() {
        main.post {
            connectProfiles()
            reportAll()
            applyScan()
        }
    }

    fun setScanning(on: Boolean) {
        main.post {
            wantScan = on
            applyScan()
        }
    }

    /** The app is on screen: then the scan runs at full speed. */
    fun setForeground(on: Boolean) {
        main.post {
            if (foreground == on) return@post
            foreground = on
            if (scanning) restartScan()
        }
    }

    private fun startOnMain() {
        if (!receiverRegistered) {
            val filter = IntentFilter().apply {
                addAction(BluetoothAdapter.ACTION_STATE_CHANGED)
                addAction(BluetoothAdapter.ACTION_LOCAL_NAME_CHANGED)
                addAction(BluetoothDevice.ACTION_ACL_CONNECTED)
                addAction(BluetoothDevice.ACTION_ACL_DISCONNECTED)
                addAction(BluetoothDevice.ACTION_BOND_STATE_CHANGED)
                addAction(BluetoothDevice.ACTION_NAME_CHANGED)
                addAction(BluetoothDevice.ACTION_UUID)
                addAction(BluetoothA2dp.ACTION_CONNECTION_STATE_CHANGED)
                addAction(BluetoothHeadset.ACTION_CONNECTION_STATE_CHANGED)
                addAction(ACTION_BATTERY_LEVEL_CHANGED)
                addAction(ACTION_SDP_RECORD)
                addAction(LocationManager.MODE_CHANGED_ACTION)
            }
            // Bluetooth broadcasts come from the Bluetooth app, not from us.
            ContextCompat.registerReceiver(context, receiver, filter, ContextCompat.RECEIVER_EXPORTED)
            receiverRegistered = true
        }
        connectProfiles()
        reportAll()
        applyScan()
    }

    private fun stopOnMain() {
        wantScan = false
        applyScan()
        main.removeCallbacksAndMessages(null)
        watchScheduled = false
        if (receiverRegistered) {
            runCatching { context.unregisterReceiver(receiver) }
            receiverRegistered = false
        }
        for ((type, proxy) in profiles) runCatching { adapter?.closeProfileProxy(type, proxy) }
        profiles.clear()
    }

    // ------------------------------------------------------------------
    // Classic devices

    private fun connectProfiles() {
        val ad = adapter ?: return
        if (!Permissions.canConnect(context)) return
        for (type in intArrayOf(BluetoothProfile.A2DP, BluetoothProfile.HEADSET)) {
            if (type in profiles) continue
            ad.getProfileProxy(context, object : BluetoothProfile.ServiceListener {
                override fun onServiceConnected(profile: Int, proxy: BluetoothProfile) {
                    profiles[profile] = proxy
                    reportAll()
                }

                override fun onServiceDisconnected(profile: Int) {
                    profiles.remove(profile)
                }
            }, type)
        }
    }

    private fun reportAll() {
        val ad = adapter
        if (ad == null) {
            Mobile.onAdapter(false, false, "", "")
            return
        }
        val canConnect = Permissions.canConnect(context)
        val problem = when {
            canConnect && Permissions.canScan(context) -> ""
            Build.VERSION.SDK_INT >= 31 -> context.getString(R.string.permission_nearby)
            else -> context.getString(R.string.permission_location)
        }
        val name = if (canConnect) runCatching { ad.name }.getOrNull().orEmpty() else ""
        Mobile.onAdapter(true, ad.isEnabled, name, problem)
        if (!canConnect || !ad.isEnabled) return
        val bonded = runCatching { ad.bondedDevices }.getOrNull().orEmpty()
        for (d in bonded) report(d)
    }

    private fun report(d: BluetoothDevice, connectedNow: Boolean? = null) {
        if (!Permissions.canConnect(context)) return
        val address = d.address ?: return
        val name = runCatching { if (Build.VERSION.SDK_INT >= 30) d.alias ?: d.name else d.name }
            .getOrNull().orEmpty()
        val audio = d.bluetoothClass?.majorDeviceClass == BluetoothClass.Device.Major.AUDIO_VIDEO
        val hasAAP = d.uuids?.any { it.uuid.toString().equals(AAP_UUID, ignoreCase = true) } == true
        val looksApple = name.contains("AirPods", ignoreCase = true) || name.contains("Beats", ignoreCase = true) ||
            address in productIds
        if (!audio && !hasAAP && !looksApple) return
        val connected = connectedNow ?: isConnected(d)
        val bondedNow = d.bondState == BluetoothDevice.BOND_BONDED
        send(address, Reported(name, connected, bondedNow, audio, hasAAP, hasAAP || looksApple))
        if (connected) {
            askDeviceId(d)
            reportBattery(d)
        } else {
            didTries.remove(address) // ask again at the next connection, unless it answered
            batteries.remove(address)
        }
    }

    private data class Reported(
        val name: String,
        val connected: Boolean,
        val paired: Boolean,
        val audio: Boolean,
        val hasAAP: Boolean,
        val apple: Boolean,
    )

    private fun send(address: String, r: Reported) {
        reported[address] = r
        Mobile.onDevice(address, r.name, r.connected, r.paired, r.audio, r.hasAAP)
    }

    /** The radio went off: every link is gone (some phones send no ACL broadcasts then). */
    private fun disconnectAll() {
        aclConnected.clear()
        batteries.clear()
        for ((address, r) in reported.toList()) {
            if (r.connected) send(address, r.copy(connected = false))
        }
    }

    private val isConnectedMethod by lazy {
        runCatching { BluetoothDevice::class.java.getMethod("isConnected") }.getOrNull()
    }

    private fun isConnected(d: BluetoothDevice): Boolean {
        // Hidden but widely available; the most accurate (ACL level).
        val m = isConnectedMethod
        if (m != null) {
            try {
                return m.invoke(d) as Boolean
            } catch (e: Exception) {
            }
        }
        if (d.address in aclConnected) return true
        return profiles.values.any { p ->
            runCatching { p.getConnectionState(d) == BluetoothProfile.STATE_CONNECTED }.getOrDefault(false)
        }
    }

    private fun airPodsConnected() = reported.values.any { it.connected && it.apple }

    // ------------------------------------------------------------------
    // The exact model: the Device ID record (SDP), as on the desktop.
    // Android reads it only when asked, with the hidden sdpSearch(); the
    // record arrives as a broadcast.

    private val productIds = mutableMapOf<String, Int>()
    private val didTries = mutableMapOf<String, Int>()
    private val didPending = mutableSetOf<String>()

    private val sdpSearchMethod by lazy {
        runCatching { BluetoothDevice::class.java.getMethod("sdpSearch", ParcelUuid::class.java) }.getOrNull()
    }

    private fun askDeviceId(d: BluetoothDevice) {
        val address = d.address ?: return
        if (address in productIds || address in didPending || (didTries[address] ?: 0) >= 2) return
        didPending += address
        // After the connection settled: the phone runs its own searches first.
        main.postDelayed({ searchDeviceId(d) }, 3_000)
    }

    private fun searchDeviceId(d: BluetoothDevice) {
        val address = d.address
        if (address in productIds || reported[address]?.connected != true) {
            didPending -= address
            return
        }
        didTries[address] = (didTries[address] ?: 0) + 1
        val started = runCatching { sdpSearchMethod?.invoke(d, PNP_INFORMATION) as? Boolean }.getOrNull()
        if (started != true) Log.i(SyncPodsCore.TAG, "the Device ID search is not available")
        // No record within 15 seconds: one more try.
        main.postDelayed({
            didPending -= address
            if (address !in productIds && reported[address]?.connected == true) askDeviceId(d)
        }, 15_000)
    }

    private fun onSdpRecord(intent: Intent) {
        val d = intent.device() ?: return
        val record = runCatching {
            @Suppress("DEPRECATION")
            intent.getParcelableExtra<Parcelable>(EXTRA_SDP_RECORD)
        }.getOrNull() ?: return
        if (record.javaClass.name != "android.bluetooth.SdpDipRecord") return
        val source = intGetter(record, "getVendorIdSource") ?: return
        val vendor = intGetter(record, "getVendorId") ?: return
        val product = intGetter(record, "getProductId") ?: return
        Log.i(SyncPodsCore.TAG, "Device ID record: source $source, vendor $vendor, product $product")
        if (source == 1 && vendor == APPLE) productIds[d.address] = product
        Mobile.onDeviceID(d.address, source, vendor, product)
    }

    private fun intGetter(o: Any, name: String): Int? =
        try {
            o.javaClass.getMethod(name).invoke(o) as? Int
        } catch (e: Exception) {
            null
        }

    // ------------------------------------------------------------------
    // The battery level headphones report over the hands-free profile, as
    // Android's Bluetooth settings show it: one level for both AirPods. The
    // Go side shows it while no AirPods broadcasts arrive.

    private val batteries = mutableMapOf<String, Int>()

    private val batteryLevelMethod by lazy {
        runCatching { BluetoothDevice::class.java.getMethod("getBatteryLevel") }.getOrNull()
    }

    private fun reportBattery(d: BluetoothDevice) {
        val level = runCatching { batteryLevelMethod?.invoke(d) as? Int }.getOrNull() ?: return
        sendBattery(d.address ?: return, level)
    }

    private fun sendBattery(address: String, level: Int) {
        val l = if (level in 0..100) level else -1
        if (batteries[address] == l) return
        batteries[address] = l
        Mobile.onHeadsetBattery(address, l)
    }

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(ctx: Context, intent: Intent) {
            when (intent.action) {
                BluetoothAdapter.ACTION_STATE_CHANGED -> {
                    val state = intent.getIntExtra(BluetoothAdapter.EXTRA_STATE, BluetoothAdapter.ERROR)
                    if (state != BluetoothAdapter.STATE_ON) {
                        scanning = false // the scan dies with the radio
                        disconnectAll()
                    }
                    reportAll()
                    applyScan()
                }
                BluetoothAdapter.ACTION_LOCAL_NAME_CHANGED -> reportAll()
                BluetoothDevice.ACTION_ACL_CONNECTED -> intent.device()?.let {
                    aclConnected += it.address
                    report(it, true)
                }
                BluetoothDevice.ACTION_ACL_DISCONNECTED -> intent.device()?.let {
                    aclConnected -= it.address
                    report(it, false)
                }
                BluetoothDevice.ACTION_BOND_STATE_CHANGED -> intent.device()?.let {
                    if (it.bondState == BluetoothDevice.BOND_NONE) {
                        reported.remove(it.address)
                        Mobile.onDeviceRemoved(it.address)
                    } else {
                        report(it)
                    }
                }
                ACTION_BATTERY_LEVEL_CHANGED -> intent.device()?.let {
                    if (it.address in reported) sendBattery(it.address, intent.getIntExtra(EXTRA_BATTERY_LEVEL, -1))
                }
                ACTION_SDP_RECORD -> onSdpRecord(intent)
                LocationManager.MODE_CHANGED_ACTION -> if (scanning) restartScan() else applyScan()
                else -> intent.device()?.let { report(it) } // name, SDP records, profiles
            }
        }
    }

    private fun Intent.device(): BluetoothDevice? =
        if (Build.VERSION.SDK_INT >= 33) {
            getParcelableExtra(BluetoothDevice.EXTRA_DEVICE, BluetoothDevice::class.java)
        } else {
            @Suppress("DEPRECATION")
            getParcelableExtra<BluetoothDevice>(BluetoothDevice.EXTRA_DEVICE)
        }

    // ------------------------------------------------------------------
    // BLE advertisements
    //
    // Phones differ: some hardware filters never match, some scans fail to
    // start, and Android slows a scan down after 30 minutes. So the scan
    // restarts every 25 minutes, retries after a failure, and runs without
    // the hardware filter when the filtered scan has delivered nothing for
    // a while although AirPods are connected and the screen is on.

    private var wantScan = false
    private var scanning = false
    private var foreground = false
    private var scanFast = false // the running scan is the full-speed one
    private var unfiltered = false
    private var filteredWorked = false
    private var unfilteredWorked = false
    private var flips = 0
    private var lastStartAt = 0L
    private var scanStartedAt = 0L
    private var lastResultAt = 0L
    private var scanError = 0
    private var failures = 0
    private var watchScheduled = false
    private var reportedScan = ""

    private val retry = Runnable { applyScan() }
    private val restart = Runnable { restartScan() }
    private val watchdog = Runnable {
        watchScheduled = false
        checkScan()
    }

    private val scanCallback = object : ScanCallback() {
        override fun onScanResult(callbackType: Int, result: ScanResult) = onResult(result)

        override fun onBatchScanResults(results: MutableList<ScanResult>) = results.forEach(::onResult)

        override fun onScanFailed(errorCode: Int) {
            main.post { onScanError(errorCode) }
        }
    }

    private fun onResult(r: ScanResult) {
        val data = r.scanRecord?.getManufacturerSpecificData(APPLE) ?: return
        // Without the filter every Apple device nearby shows up; only
        // AirPods and Beats status messages matter.
        if (data.isEmpty() || data[0] != PROXIMITY) return
        lastResultAt = SystemClock.elapsedRealtime()
        if (unfiltered) unfilteredWorked = true else filteredWorked = true
        Mobile.onAdvertisement(r.device.address, r.rssi, data)
    }

    private fun shouldScan(): Boolean {
        val ad = adapter
        return wantScan && ad != null && ad.isEnabled && Permissions.canScan(context)
    }

    private fun applyScan() {
        if (shouldScan()) {
            if (!scanning) startScan()
            if (!watchScheduled) {
                watchScheduled = true
                main.postDelayed(watchdog, WATCH_MS)
            }
        } else {
            if (scanning) stopScan()
            main.removeCallbacks(retry)
            main.removeCallbacks(restart)
        }
        reportScan()
    }

    private fun startScan() {
        val now = SystemClock.elapsedRealtime()
        // Android ignores a sixth scan started within 30 seconds.
        val wait = lastStartAt + MIN_START_GAP_MS - now
        if (lastStartAt != 0L && wait > 0) {
            main.removeCallbacks(retry)
            main.postDelayed(retry, wait)
            return
        }
        val scanner = adapter?.bluetoothLeScanner ?: return
        // Only AirPods/Beats status messages: Apple data starting with type 0x07.
        val filters = if (unfiltered) {
            null
        } else {
            listOf(ScanFilter.Builder().setManufacturerData(APPLE, byteArrayOf(PROXIMITY), byteArrayOf(0xFF.toByte())).build())
        }
        val fast = foreground
        val settings = ScanSettings.Builder()
            .setScanMode(if (fast) ScanSettings.SCAN_MODE_LOW_LATENCY else ScanSettings.SCAN_MODE_BALANCED)
            .build()
        try {
            scanner.startScan(filters, settings, scanCallback)
        } catch (e: Exception) {
            Log.w(SyncPodsCore.TAG, "cannot start the BLE scan", e)
            main.removeCallbacks(retry)
            main.postDelayed(retry, 10_000)
            return
        }
        lastStartAt = now
        scanStartedAt = now
        scanFast = fast
        scanning = true
    }

    private fun stopScan() {
        runCatching { adapter?.bluetoothLeScanner?.stopScan(scanCallback) }
        scanning = false
    }

    /** Restarts the scan with the current settings, as often as Android allows. */
    private fun restartScan() {
        val wait = lastStartAt + MIN_START_GAP_MS - SystemClock.elapsedRealtime()
        if (wait > 0) {
            main.removeCallbacks(restart)
            main.postDelayed(restart, wait)
            return
        }
        if (scanning) stopScan()
        applyScan()
    }

    private fun onScanError(code: Int) {
        Log.w(SyncPodsCore.TAG, "BLE scan failed: $code")
        if (code == SCAN_FAILED_ALREADY_STARTED) {
            scanning = true // our scan still runs
            return
        }
        scanning = false
        scanError = code
        failures++
        // No room for one more hardware filter, or no filters at all: scan without.
        if (code == SCAN_FAILED_FEATURE_UNSUPPORTED || code == SCAN_FAILED_OUT_OF_HARDWARE_RESOURCES) unfiltered = true
        reportScan()
        // Try again, waiting longer after each failure (10 seconds to 5 minutes).
        main.removeCallbacks(retry)
        main.postDelayed(retry, minOf(10_000L shl minOf(failures - 1, 5), 300_000L))
    }

    /** Every 15 seconds while scanning is wanted. */
    private fun checkScan() {
        if (!shouldScan() || !scanning) {
            applyScan()
            return
        }
        val now = SystemClock.elapsedRealtime()
        val quiet = lastResultAt < scanStartedAt && now - scanStartedAt > (QUIET_MS shl minOf(flips, 4))
        when {
            // Android slows a scan down after 30 minutes; the app came to
            // the front or went away.
            now - scanStartedAt > RESTART_MS || scanFast != foreground -> restartScan()
            // Nothing although AirPods are connected and the screen is on.
            // Some phones' hardware filters never match: try the other way,
            // unless one of them already worked on this phone.
            quiet && airPodsConnected() && interactive() && !filteredWorked && !(unfiltered && unfilteredWorked) -> {
                unfiltered = !unfiltered
                flips++
                Log.i(SyncPodsCore.TAG, if (unfiltered) "no AirPods broadcasts: scanning without the hardware filter" else "no broadcasts without the filter either: back to the filtered scan")
                restartScan()
            }
        }
        applyScan()
    }

    /** Tells the Go side how the scan is doing, when that changed. */
    private fun reportScan() {
        val want = shouldScan()
        if (scanning) scanError = 0
        val state = when {
            !want -> "off"
            scanning -> "running"
            scanError != 0 -> "failed"
            else -> "off"
        }
        // Android 11 and older deliver no scan results while location is
        // off; some newer phones neither.
        val quiet = scanning && lastResultAt < scanStartedAt && SystemClock.elapsedRealtime() - scanStartedAt > QUIET_MS
        val needLocation = want && locationOff() && (Build.VERSION.SDK_INT < 31 || (quiet && airPodsConnected()))
        val key = "$state/$scanError/$unfiltered/$needLocation"
        if (key == reportedScan) return
        reportedScan = key
        Mobile.onScan(state, if (state == "failed") scanError else 0, want && unfiltered, needLocation)
    }

    private fun locationOff(): Boolean {
        val lm = context.getSystemService(LocationManager::class.java) ?: return false
        return !LocationManagerCompat.isLocationEnabled(lm)
    }

    private fun interactive() = context.getSystemService(PowerManager::class.java)?.isInteractive != false

    companion object {
        const val APPLE = 0x004C
        const val AAP_UUID = "74ec2172-0bad-4d01-8f77-997b2be0722a"

        /** Apple's AirPods/Beats status message ("proximity pairing"). */
        private const val PROXIMITY: Byte = 0x07

        /** The Device ID (PnP Information) service. */
        private val PNP_INFORMATION: ParcelUuid = ParcelUuid.fromString("00001200-0000-1000-8000-00805f9b34fb")

        // Hidden in BluetoothDevice, sent by the Bluetooth app.
        private const val ACTION_BATTERY_LEVEL_CHANGED = "android.bluetooth.device.action.BATTERY_LEVEL_CHANGED"
        private const val EXTRA_BATTERY_LEVEL = "android.bluetooth.device.extra.BATTERY_LEVEL"
        private const val ACTION_SDP_RECORD = "android.bluetooth.device.action.SDP_RECORD"
        private const val EXTRA_SDP_RECORD = "android.bluetooth.device.extra.SDP_RECORD"

        // ScanCallback error codes (some are public only on newer Android).
        private const val SCAN_FAILED_ALREADY_STARTED = 1
        private const val SCAN_FAILED_FEATURE_UNSUPPORTED = 4
        private const val SCAN_FAILED_OUT_OF_HARDWARE_RESOURCES = 5

        private const val WATCH_MS = 15_000L
        private const val QUIET_MS = 40_000L
        private const val RESTART_MS = 25 * 60_000L
        private const val MIN_START_GAP_MS = 8_000L
    }
}
