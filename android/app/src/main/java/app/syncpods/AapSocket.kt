package app.syncpods

import android.annotation.SuppressLint
import android.bluetooth.BluetoothAdapter
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothManager
import android.bluetooth.BluetoothSocket
import android.content.Context
import android.os.Build
import android.os.ParcelUuid
import app.syncpods.core.mobile.Socket
import org.lsposed.hiddenapibypass.HiddenApiBypass
import java.io.IOException
import java.lang.reflect.InvocationTargetException

/**
 * The AirPods control channel (AAP): an L2CAP channel on PSM 0x1001 over
 * Bluetooth Classic. Android has no public API for Classic L2CAP sockets,
 * so the socket is made through BluetoothSocket's hidden constructor (its
 * shape changed between releases), falling back to the hidden
 * BluetoothDevice.createL2capSocket(int). Android 17, the March 2026
 * update of Android 16 on Pixel phones and Android 16 on OnePlus, OPPO and
 * realme accept the channel without root; older stacks usually refuse it,
 * and the Go side then explains that these settings need root.
 */
class AapSocket private constructor(private val socket: BluetoothSocket) : Socket {
    private val input = socket.inputStream
    private val output = socket.outputStream
    private val buffer = ByteArray(maxOf(socket.maxReceivePacketSize, 1024))

    /** One L2CAP packet per read. */
    override fun read(): ByteArray {
        val n = input.read(buffer)
        if (n < 0) throw IOException("channel closed")
        return buffer.copyOf(n)
    }

    override fun write(p: ByteArray?) {
        if (p == null) return
        output.write(p)
        output.flush()
    }

    override fun close() {
        socket.close()
    }

    companion object {
        private const val PSM = 0x1001
        private const val TYPE_L2CAP = 3

        /** The service record AirPods publish for AAP. */
        private val AAP_UUID: ParcelUuid = ParcelUuid.fromString("74ec2172-0bad-4d01-8f77-997b2be0722a")

        @SuppressLint("MissingPermission")
        fun open(context: Context, address: String): AapSocket {
            val adapter = context.getSystemService(BluetoothManager::class.java)?.adapter
                ?: throw IOException("no Bluetooth adapter")
            val socket = create(adapter, adapter.getRemoteDevice(address))
            try {
                socket.connect()
            } catch (e: IOException) {
                runCatching { socket.close() }
                throw e
            }
            return AapSocket(socket)
        }

        private fun create(adapter: BluetoothAdapter, device: BluetoothDevice): BluetoothSocket {
            HiddenApi.exempt()
            var failure: Throwable? = null
            for ((types, args) in constructors(adapter, device)) {
                val constructor = try {
                    BluetoothSocket::class.java.getDeclaredConstructor(*types)
                } catch (e: ReflectiveOperationException) {
                    continue
                } catch (e: SecurityException) {
                    continue
                }
                try {
                    constructor.isAccessible = true
                    return constructor.newInstance(*args)
                } catch (e: InvocationTargetException) {
                    failure = e.targetException
                } catch (e: ReflectiveOperationException) {
                    continue
                } catch (e: SecurityException) {
                    continue
                }
            }
            for (name in arrayOf("createL2capSocket", "createInsecureL2capSocket")) {
                val method = try {
                    BluetoothDevice::class.java.getDeclaredMethod(name, Int::class.javaPrimitiveType)
                } catch (e: ReflectiveOperationException) {
                    continue
                } catch (e: SecurityException) {
                    continue
                }
                try {
                    method.isAccessible = true
                    return method.invoke(device, PSM) as BluetoothSocket
                } catch (e: InvocationTargetException) {
                    failure = e.targetException
                } catch (e: ReflectiveOperationException) {
                    continue
                } catch (e: SecurityException) {
                    continue
                }
            }
            // A constructor that exists but throws is a real error (Bluetooth
            // off, say), not a missing feature.
            failure?.let { throw (it as? IOException) ?: IOException(it) }
            throw UnsupportedOperationException("unsupported: no Bluetooth Classic L2CAP sockets on this phone")
        }

        /**
         * BluetoothSocket's hidden constructor, newest shape first: Android
         * 16 QPR3 and later, Android 15–16, a variant some Android 16 builds
         * use, Android 9–13 (the int after the type is an unused descriptor)
         * and Android 14.
         */
        private fun constructors(adapter: BluetoothAdapter, device: BluetoothDevice): List<Pair<Array<Class<*>>, Array<Any>>> {
            val int = Int::class.javaPrimitiveType!!
            val bool = Boolean::class.javaPrimitiveType!!
            val dev = BluetoothDevice::class.java
            val uuid = ParcelUuid::class.java
            return listOf(
                arrayOf<Class<*>>(BluetoothAdapter::class.java, dev, int, bool, bool, int, uuid) to
                    arrayOf<Any>(adapter, device, TYPE_L2CAP, true, true, PSM, AAP_UUID),
                arrayOf<Class<*>>(dev, int, bool, bool, int, uuid) to
                    arrayOf<Any>(device, TYPE_L2CAP, true, true, PSM, AAP_UUID),
                arrayOf<Class<*>>(dev, int, int, bool, bool, int, uuid) to
                    arrayOf<Any>(device, TYPE_L2CAP, 1, true, true, PSM, AAP_UUID),
                arrayOf<Class<*>>(int, int, bool, bool, dev, int, uuid) to
                    arrayOf<Any>(TYPE_L2CAP, 1, true, true, device, PSM, AAP_UUID),
                arrayOf<Class<*>>(int, bool, bool, dev, int, uuid) to
                    arrayOf<Any>(TYPE_L2CAP, true, true, device, PSM, AAP_UUID),
            )
        }
    }
}

/** Opens the hidden android.bluetooth APIs SyncPods relies on (Android 9+ blocks them). */
object HiddenApi {
    @Volatile
    private var done = false

    fun exempt() {
        if (done || Build.VERSION.SDK_INT < 28) return
        done = runCatching { HiddenApiBypass.addHiddenApiExemptions("Landroid/bluetooth/") }.getOrDefault(false)
    }
}
