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
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.Log
import androidx.core.content.ContextCompat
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
    private var wantScan = false
    private var scanning = false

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
        val looksApple = name.contains("AirPods", ignoreCase = true) || name.contains("Beats", ignoreCase = true)
        if (!audio && !hasAAP && !looksApple) return
        val bondedNow = d.bondState == BluetoothDevice.BOND_BONDED
        send(address, Reported(name, connectedNow ?: isConnected(d), bondedNow, audio, hasAAP))
    }

    private data class Reported(
        val name: String,
        val connected: Boolean,
        val paired: Boolean,
        val audio: Boolean,
        val hasAAP: Boolean,
    )

    private fun send(address: String, r: Reported) {
        reported[address] = r
        Mobile.onDevice(address, r.name, r.connected, r.paired, r.audio, r.hasAAP)
    }

    /** The radio went off: every link is gone (some phones send no ACL broadcasts then). */
    private fun disconnectAll() {
        aclConnected.clear()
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

    private val scanCallback = object : ScanCallback() {
        override fun onScanResult(callbackType: Int, result: ScanResult) = onResult(result)

        override fun onBatchScanResults(results: MutableList<ScanResult>) = results.forEach(::onResult)

        override fun onScanFailed(errorCode: Int) {
            Log.w(SyncPodsCore.TAG, "BLE scan failed: $errorCode")
            scanning = false
        }
    }

    private fun onResult(r: ScanResult) {
        val data = r.scanRecord?.getManufacturerSpecificData(APPLE) ?: return
        Mobile.onAdvertisement(r.device.address, r.rssi, data)
    }

    private fun applyScan() {
        val ad = adapter
        val should = wantScan && ad != null && ad.isEnabled && Permissions.canScan(context)
        if (should == scanning) return
        val scanner = ad?.bluetoothLeScanner
        if (should) {
            if (scanner == null) return
            // Only AirPods/Beats status messages: Apple data starting with type 0x07.
            val filter = ScanFilter.Builder()
                .setManufacturerData(APPLE, byteArrayOf(0x07), byteArrayOf(0xFF.toByte()))
                .build()
            val settings = ScanSettings.Builder()
                .setScanMode(ScanSettings.SCAN_MODE_BALANCED)
                .build()
            try {
                scanner.startScan(listOf(filter), settings, scanCallback)
                scanning = true
            } catch (e: Exception) {
                Log.w(SyncPodsCore.TAG, "cannot start the BLE scan", e)
            }
        } else {
            runCatching { scanner?.stopScan(scanCallback) }
            scanning = false
        }
    }

    companion object {
        const val APPLE = 0x004C
        const val AAP_UUID = "74ec2172-0bad-4d01-8f77-997b2be0722a"
    }
}
