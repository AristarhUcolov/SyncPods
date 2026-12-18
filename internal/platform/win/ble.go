//go:build windows

package win

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/saltosystems/winrt-go"
	wbt "github.com/saltosystems/winrt-go/windows/devices/bluetooth"
	"github.com/saltosystems/winrt-go/windows/devices/bluetooth/advertisement"
	"github.com/saltosystems/winrt-go/windows/foundation"
	"github.com/saltosystems/winrt-go/windows/storage/streams"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

const appleCompanyID = 0x004C

// bleLoop owns the WinRT advertisement watcher. WinRT objects are created
// and stopped on one locked OS thread.
func (b *Backend) bleLoop(ctx context.Context, events chan<- platform.Event) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.RoInitialize(1); err != nil {
		b.log.Debug("RoInitialize", "err", err)
	}

	var w *watcher
	want := false
	stopped := make(chan wbt.BluetoothError, 1)
	retry := time.NewTimer(time.Hour)
	retry.Stop()
	defer func() {
		if w != nil {
			w.close()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case want = <-b.scanCh:
		case code := <-stopped:
			if w != nil {
				w.close()
				w = nil
			}
			b.log.Info("BLE watcher stopped", "code", int(code))
			b.updateAdapter(func() {
				b.bleOff = code == wbt.BluetoothErrorRadioNotAvailable
				b.bleErr = ""
				if code == wbt.BluetoothErrorDisabledByUser || code == wbt.BluetoothErrorDisabledByPolicy {
					b.bleErr = "Bluetooth access is disabled in Windows privacy settings"
				}
			})
			retry.Reset(5 * time.Second)
			continue
		case <-retry.C:
		}

		if want && w == nil {
			nw, err := startWatcher(func(ad platform.Advertisement) {
				select {
				case events <- ad:
				default:
				}
			}, func(code wbt.BluetoothError) {
				select {
				case stopped <- code:
				default:
				}
			})
			if err != nil {
				b.log.Warn("cannot start BLE watcher", "err", err)
				b.updateAdapter(func() { b.bleErr = "BLE: " + err.Error() })
				retry.Reset(10 * time.Second)
				continue
			}
			w = nw
			b.log.Info("BLE scanning started")
			b.updateAdapter(func() { b.bleOff, b.bleErr = false, "" })
		} else if !want && w != nil {
			w.close()
			w = nil
			b.log.Info("BLE scanning stopped")
			b.updateAdapter(func() { b.bleOff, b.bleErr = false, "" })
		}
	}
}

type watcher struct {
	w         *advertisement.BluetoothLEAdvertisementWatcher
	recv      *foundation.TypedEventHandler
	stop      *foundation.TypedEventHandler
	recvToken foundation.EventRegistrationToken
	stopToken foundation.EventRegistrationToken
	stopping  atomic.Bool
	done      chan struct{}
}

func startWatcher(onAd func(platform.Advertisement), onStop func(wbt.BluetoothError)) (*watcher, error) {
	aw, err := advertisement.NewBluetoothLEAdvertisementWatcher()
	if err != nil {
		return nil, err
	}
	w := &watcher{w: aw, done: make(chan struct{})}
	// Passive scanning: AirPods put everything in the advertisement itself,
	// and not sending scan requests keeps the radio free for audio.
	if err := aw.SetScanningMode(advertisement.BluetoothLEScanningModePassive); err != nil {
		aw.Release()
		return nil, fmt.Errorf("scanning mode: %w", err)
	}

	recvGUID := winrt.ParameterizedInstanceGUID(foundation.GUIDTypedEventHandler,
		advertisement.SignatureBluetoothLEAdvertisementWatcher,
		advertisement.SignatureBluetoothLEAdvertisementReceivedEventArgs)
	w.recv = foundation.NewTypedEventHandler(ole.NewGUID(recvGUID), func(_ *foundation.TypedEventHandler, _, arg unsafe.Pointer) {
		if ad, ok := readAdvertisement((*advertisement.BluetoothLEAdvertisementReceivedEventArgs)(arg)); ok {
			onAd(ad)
		}
	})
	stopGUID := winrt.ParameterizedInstanceGUID(foundation.GUIDTypedEventHandler,
		advertisement.SignatureBluetoothLEAdvertisementWatcher,
		advertisement.SignatureBluetoothLEAdvertisementWatcherStoppedEventArgs)
	w.stop = foundation.NewTypedEventHandler(ole.NewGUID(stopGUID), func(_ *foundation.TypedEventHandler, _, arg unsafe.Pointer) {
		args := (*advertisement.BluetoothLEAdvertisementWatcherStoppedEventArgs)(arg)
		code, _ := args.GetError()
		if w.stopping.Load() {
			select {
			case <-w.done:
			default:
				close(w.done)
			}
			return
		}
		onStop(code)
	})

	if w.recvToken, err = aw.AddReceived(w.recv); err != nil {
		w.release()
		return nil, err
	}
	if w.stopToken, err = aw.AddStopped(w.stop); err != nil {
		w.release()
		return nil, err
	}
	if err := aw.Start(); err != nil {
		w.release()
		return nil, err
	}
	return w, nil
}

func (w *watcher) close() {
	w.stopping.Store(true)
	if err := w.w.Stop(); err == nil {
		select {
		case <-w.done:
		case <-time.After(2 * time.Second):
		}
	}
	w.release()
}

func (w *watcher) release() {
	_ = w.w.RemoveReceived(w.recvToken)
	_ = w.w.RemoveStopped(w.stopToken)
	w.recv.Release()
	w.stop.Release()
	w.w.Release()
}

// readAdvertisement extracts Apple proximity-pairing data from an event.
func readAdvertisement(args *advertisement.BluetoothLEAdvertisementReceivedEventArgs) (platform.Advertisement, bool) {
	adv, err := args.GetAdvertisement()
	if err != nil || adv == nil {
		return platform.Advertisement{}, false
	}
	defer adv.Release()
	vec, err := adv.GetManufacturerData()
	if err != nil || vec == nil {
		return platform.Advertisement{}, false
	}
	defer vec.Release()

	var data []byte
	n, _ := vec.GetSize()
	for i := uint32(0); i < n; i++ {
		el, err := vec.GetAt(i)
		if err != nil || el == nil {
			continue
		}
		md := (*advertisement.BluetoothLEManufacturerData)(el)
		if cid, _ := md.GetCompanyId(); cid == appleCompanyID && data == nil {
			if buf, err := md.GetData(); err == nil && buf != nil {
				data = bufferBytes(buf)
				buf.Release()
			}
		}
		md.Release()
	}
	if !hasProximity(data) {
		return platform.Advertisement{}, false
	}
	addr, _ := args.GetBluetoothAddress()
	rssi, _ := args.GetRawSignalStrengthInDBm()
	return platform.Advertisement{Address: formatAddress(addr), RSSI: int(rssi), Data: data, At: time.Now()}, true
}

func bufferBytes(buf *streams.IBuffer) []byte {
	n, err := buf.GetLength()
	if err != nil || n == 0 {
		return nil
	}
	r, err := streams.DataReaderFromBuffer(buf)
	if err != nil {
		return nil
	}
	defer r.Release()
	b, err := r.ReadBytes(n)
	if err != nil {
		return nil
	}
	return b
}

// hasProximity reports whether Apple manufacturer data contains a
// proximity-pairing record (type 0x07). Phones, watches and Macs send other
// record types, which are dropped here to keep the engine quiet.
func hasProximity(data []byte) bool {
	for i := 0; i+1 < len(data); {
		if data[i] == 0x07 {
			return true
		}
		i += 2 + int(data[i+1])
	}
	return false
}

// formatAddress turns a 48-bit address into "AA:BB:CC:DD:EE:FF".
func formatAddress(a uint64) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
		byte(a>>40), byte(a>>32), byte(a>>24), byte(a>>16), byte(a>>8), byte(a))
}
