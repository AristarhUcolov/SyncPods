//go:build windows

package win

import (
	"context"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

var (
	modBT               = windows.NewLazySystemDLL("BluetoothApis.dll")
	procFindFirstRadio  = modBT.NewProc("BluetoothFindFirstRadio")
	procFindRadioClose  = modBT.NewProc("BluetoothFindRadioClose")
	procGetRadioInfo    = modBT.NewProc("BluetoothGetRadioInfo")
	procFindFirstDevice = modBT.NewProc("BluetoothFindFirstDevice")
	procFindNextDevice  = modBT.NewProc("BluetoothFindNextDevice")
	procFindDeviceClose = modBT.NewProc("BluetoothFindDeviceClose")
)

// BLUETOOTH_FIND_RADIO_PARAMS
type btFindRadioParams struct {
	Size uint32
}

// BLUETOOTH_RADIO_INFO
type btRadioInfo struct {
	Size         uint32
	_            uint32
	Address      uint64
	Name         [248]uint16
	ClassOfDev   uint32
	LMPSubver    uint16
	Manufacturer uint16
}

// BLUETOOTH_DEVICE_SEARCH_PARAMS
type btSearchParams struct {
	Size                uint32
	ReturnAuthenticated int32
	ReturnRemembered    int32
	ReturnUnknown       int32
	ReturnConnected     int32
	IssueInquiry        int32
	TimeoutMultiplier   uint8
	Radio               windows.Handle
}

// BLUETOOTH_DEVICE_INFO
type btDeviceInfo struct {
	Size          uint32
	_             uint32
	Address       uint64
	ClassOfDevice uint32
	Connected     int32
	Remembered    int32
	Authenticated int32
	LastSeen      windows.Systemtime
	LastUsed      windows.Systemtime
	Name          [248]uint16
}

// findRadio returns whether a radio exists and its name.
func findRadio() (bool, string) {
	if procFindFirstRadio.Find() != nil {
		return false, ""
	}
	p := btFindRadioParams{Size: uint32(unsafe.Sizeof(btFindRadioParams{}))}
	var radio windows.Handle
	h, _, _ := procFindFirstRadio.Call(uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&radio)))
	if h == 0 {
		return false, ""
	}
	defer procFindRadioClose.Call(h)
	defer windows.CloseHandle(radio)
	info := btRadioInfo{Size: uint32(unsafe.Sizeof(btRadioInfo{}))}
	name := ""
	if r, _, _ := procGetRadioInfo.Call(uintptr(radio), uintptr(unsafe.Pointer(&info))); r == 0 {
		name = windows.UTF16ToString(info.Name[:])
	}
	return true, name
}

// listDevices returns the remembered and connected Classic devices. The AAP
// service nodes add what the Bluetooth API leaves out: whether a device is
// AirPods or Beats, and its exact model.
func listDevices(nodes []aapNode) []platform.Device {
	if procFindFirstDevice.Find() != nil {
		return nil
	}
	services := map[string]aapNode{}
	for _, n := range nodes {
		services[n.Address] = n
	}
	p := btSearchParams{
		Size:                uint32(unsafe.Sizeof(btSearchParams{})),
		ReturnAuthenticated: 1,
		ReturnRemembered:    1,
		ReturnConnected:     1,
	}
	info := btDeviceInfo{Size: uint32(unsafe.Sizeof(btDeviceInfo{}))}
	h, _, _ := procFindFirstDevice.Call(uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&info)))
	if h == 0 {
		return nil
	}
	defer procFindDeviceClose.Call(h)
	var out []platform.Device
	for {
		name := windows.UTF16ToString(info.Name[:])
		address := formatAddress(info.Address)
		major := (info.ClassOfDevice >> 8) & 0x1F
		audio := major == 0x04
		node, hasAAP := services[address]
		apple := models.LooksLikeAppleAudio(name) || node.appleProduct() != 0
		if audio || apple || hasAAP {
			out = append(out, platform.Device{
				Address:   address,
				Name:      name,
				Connected: info.Connected != 0,
				Paired:    info.Authenticated != 0 || info.Remembered != 0,
				Apple:     apple,
				ProductID: node.appleProduct(),
				AAP:       hasAAP,
				Audio:     audio || apple,
			})
		}
		info = btDeviceInfo{Size: uint32(unsafe.Sizeof(btDeviceInfo{}))}
		if r, _, _ := procFindNextDevice.Call(h, uintptr(unsafe.Pointer(&info))); r == 0 {
			break
		}
	}
	return out
}

// classicLoop polls the radio and Classic devices. The API is cheap (no
// inquiry is issued), so polling every few seconds is fine.
func (b *Backend) classicLoop(ctx context.Context, events chan<- platform.Event) {
	known := map[string]platform.Device{}
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		present, name := findRadio()
		b.updateAdapter(func() {
			// Windows hides the radio while Bluetooth is turned off; once
			// a radio was seen, its absence means "off".
			if present {
				b.radioSeen, b.radioName = true, name
			}
			b.radioGone = !present
			b.radioChecked = true
		})

		nodes := aapNodes()
		if !b.updateAAPDriver(ctx, nodes, events) {
			return
		}

		seen := map[string]bool{}
		for _, d := range listDevices(nodes) {
			seen[d.Address] = true
			if old, ok := known[d.Address]; ok && old == d {
				continue
			}
			known[d.Address] = d
			select {
			case events <- d:
			case <-ctx.Done():
				return
			}
		}
		for addr, d := range known {
			if !seen[addr] {
				delete(known, addr)
				d.Removed, d.Connected = true, false
				select {
				case events <- d:
				case <-ctx.Done():
					return
				}
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// updateAAPDriver notices the SyncPods driver being installed, removed or
// blocked, and asks the engine to read Caps again. False when ctx ended.
func (b *Backend) updateAAPDriver(ctx context.Context, nodes []aapNode, events chan<- platform.Event) bool {
	ok, note := aapDriverState(aapDriverInstalled(), nodes)
	b.mu.Lock()
	changed := ok != b.aapOK || note != b.aapNote
	b.aapOK, b.aapNote = ok, note
	b.mu.Unlock()
	if !changed {
		return true
	}
	b.log.Info("SyncPods driver", "ready", ok, "note", note)
	select {
	case events <- platform.CapsChanged{}:
		return true
	case <-ctx.Done():
		return false
	}
}
