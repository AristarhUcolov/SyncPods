package app.syncpods

import android.annotation.SuppressLint
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothManager
import android.bluetooth.BluetoothSocket
import android.content.Context
import android.os.Build
import app.syncpods.core.mobile.Socket
import org.lsposed.hiddenapibypass.HiddenApiBypass
import java.io.IOException
import java.lang.reflect.InvocationTargetException

/**
 * The AirPods control channel (AAP): an L2CAP channel on PSM 0x1001 over
 * Bluetooth Classic. Android has no public API for Classic L2CAP sockets,
 * so the hidden BluetoothDevice.createL2capSocket(int) is used. Several
 * Android Bluetooth stacks refuse the channel anyway; the Go side then
 * reports that the phone needs root for these settings.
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

        @SuppressLint("MissingPermission")
        fun open(context: Context, address: String): AapSocket {
            val adapter = context.getSystemService(BluetoothManager::class.java)?.adapter
                ?: throw IOException("no Bluetooth adapter")
            val socket = create(adapter.getRemoteDevice(address))
            try {
                socket.connect()
            } catch (e: IOException) {
                runCatching { socket.close() }
                throw e
            }
            return AapSocket(socket)
        }

        private fun create(device: BluetoothDevice): BluetoothSocket {
            HiddenApi.exempt()
            for (name in arrayOf("createL2capSocket", "createInsecureL2capSocket")) {
                val method = try {
                    BluetoothDevice::class.java.getDeclaredMethod(name, Int::class.javaPrimitiveType)
                } catch (e: ReflectiveOperationException) {
                    continue
                }
                try {
                    method.isAccessible = true
                    return method.invoke(device, PSM) as BluetoothSocket
                } catch (e: InvocationTargetException) {
                    throw (e.targetException as? IOException) ?: IOException(e.targetException)
                } catch (e: ReflectiveOperationException) {
                    continue
                } catch (e: SecurityException) {
                    continue
                }
            }
            throw UnsupportedOperationException("unsupported: no Bluetooth Classic L2CAP sockets on this phone")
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
