package core

import (
	"testing"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

// bleOnly is the demo backend without the control channel, like a phone
// whose Bluetooth stack refuses it.
type bleOnly struct{ *demo.Backend }

func (bleOnly) Caps() platform.Caps { return platform.Caps{BLE: true} }

// proximityAd is an AirPods broadcast: both earbuds in the ears, levels in
// tens of percent.
func proximityAd(productID uint16, left, right, cas int) []byte {
	nib := func(v int) byte { return byte(v / 10) }
	msg := []byte{0x07, 0x19, 0x01, byte(productID), byte(productID >> 8), 0x2A,
		nib(left) | nib(right)<<4, nib(cas), 0x00, 0x00, 0x05}
	return append(msg, make([]byte, 16)...)
}

func newPhoneEngine(t *testing.T) (*Engine, *SettingsStore) {
	store := NewSettingsStore(t.TempDir())
	return NewEngine(bleOnly{demo.New(nil)}, store, nil, "test"), store
}

const phoneAddr = "AA:BB:CC:DD:EE:FF"

func connected(name string, productID uint16) platform.Device {
	return platform.Device{Address: phoneAddr, Name: name, Connected: true, Paired: true, Apple: true, Audio: true, ProductID: productID}
}

func (e *Engine) testDevice() Device {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dev == nil {
		return Device{}
	}
	return *e.dev
}

// TestHeadsetBattery: a phone that sees no AirPods broadcasts still shows
// the one level the AirPods reported to the system, until broadcasts come.
func TestHeadsetBattery(t *testing.T) {
	eng, _ := newPhoneEngine(t)
	eng.handleEvent(connected("Alex's AirPods", 0))

	eng.handleEvent(platform.HeadsetBattery{Address: phoneAddr, Level: 80})
	if b := eng.testDevice().Battery; b.Source != "hfp" || !b.Single.Available || b.Single.Level != 80 || b.Left.Available || b.Right.Available {
		t.Fatalf("battery = %+v, want the system's 80%%", b)
	}

	// A broadcast tells each earbud and the case: it takes over, and the
	// system's level goes away (the summary would show both).
	eng.handleEvent(platform.Advertisement{Address: "4A:11:22:33:44:55", RSSI: -60, Data: proximityAd(0x201B, 80, 70, 50), At: time.Now()})
	d := eng.testDevice()
	if b := d.Battery; b.Source != "ble" || b.Left.Level != 80 || b.Right.Level != 70 || b.Case.Level != 50 || b.Single.Available {
		t.Fatalf("battery after a broadcast = %+v", b)
	}
	if d.Model.ProductID != 0x201B || d.ModelSource != "ble" {
		t.Errorf("model %#x from %q, want 0x201b from the broadcast", d.Model.ProductID, d.ModelSource)
	}
	if got := batterySummary("en", d.Battery, d.Model); got != "L 80% · R 70% · Case 50%" {
		t.Errorf("summary = %q", got)
	}

	// While broadcasts keep coming, a new system level doesn't replace them,
	eng.handleEvent(platform.HeadsetBattery{Address: phoneAddr, Level: 70})
	if b := eng.testDevice().Battery; b.Source != "ble" {
		t.Errorf("a system level replaced fresh broadcast levels: %+v", b)
	}
	// but once they stopped long ago, it does.
	eng.mu.Lock()
	changed := eng.applyHeadsetBatteryLocked(time.Now().Add(hfpAfter + time.Second))
	again := eng.applyHeadsetBatteryLocked(time.Now().Add(hfpAfter + 2*time.Second))
	eng.mu.Unlock()
	if b := eng.testDevice().Battery; !changed || again || b.Source != "hfp" || b.Single.Level != 70 || b.Left.Available {
		t.Errorf("after the broadcasts stopped: changed %v, again %v, battery %+v", changed, again, b)
	}

	// An unknown level is forgotten, and so is a level from before a disconnect.
	eng.handleEvent(platform.HeadsetBattery{Address: phoneAddr, Level: -1})
	eng.mu.Lock()
	_, kept := eng.hfp[phoneAddr]
	eng.mu.Unlock()
	if kept {
		t.Error("an unknown level was kept")
	}
	eng.handleEvent(platform.HeadsetBattery{Address: phoneAddr, Level: 60})
	off := connected("Alex's AirPods", 0)
	off.Connected = false
	eng.handleEvent(off)
	eng.mu.Lock()
	_, kept = eng.hfp[phoneAddr]
	eng.mu.Unlock()
	if kept {
		t.Error("the system's level outlived the connection")
	}
}

// TestModelFromDeviceIDLater: Android reads the Device ID record only after
// the AirPods connected; the exact model then replaces the guess from the
// name, but not the user's choice.
func TestModelFromDeviceIDLater(t *testing.T) {
	eng, store := newPhoneEngine(t)
	eng.handleEvent(connected("Alex's AirPods", 0))
	if d := eng.testDevice(); d.Model.ProductID != 0x200F || d.ModelSource != "name" {
		t.Fatalf("model %#x from %q, want the guess from the name", d.Model.ProductID, d.ModelSource)
	}
	eng.handleEvent(connected("Alex's AirPods", 0x201B))
	if d := eng.testDevice(); d.Model.ProductID != 0x201B || d.ModelSource != "did" {
		t.Errorf("model %#x from %q, want 0x201b from the Device ID", d.Model.ProductID, d.ModelSource)
	}

	eng2, store2 := newPhoneEngine(t)
	if err := store2.Update(func(s *Settings) { s.ModelOverride = 0x2014 }); err != nil {
		t.Fatal(err)
	}
	eng2.handleEvent(connected("Alex's AirPods", 0))
	eng2.handleEvent(connected("Alex's AirPods", 0x201B))
	if d := eng2.testDevice(); d.Model.ProductID != 0x2014 || d.ModelSource != "override" {
		t.Errorf("model %#x from %q, want the user's choice", d.Model.ProductID, d.ModelSource)
	}
	_ = store
}

// TestWeakSignal: connected AirPods are taken from a weak broadcast that
// the threshold for other people's AirPods would drop (some phones report
// weak signals); while the model is a guess, the strongest of all models
// wins.
func TestWeakSignal(t *testing.T) {
	ad := func(eng *Engine, addr string, rssi int, productID uint16) {
		eng.handleEvent(platform.Advertisement{Address: addr, RSSI: rssi, Data: proximityAd(productID, 80, 70, 50), At: time.Now()})
	}

	// Not connected: a weak broadcast belongs to nobody.
	eng, _ := newPhoneEngine(t)
	ad(eng, "4A:11:22:33:44:55", -80, 0x201B)
	if d := eng.testDevice(); d.Battery.Source != "" {
		t.Errorf("a weak broadcast was taken without connected AirPods: %+v", d.Battery)
	}

	// Connected: the same broadcast is theirs,
	eng.handleEvent(connected("Alex's AirPods", 0))
	ad(eng, "4A:11:22:33:44:55", -80, 0x201B)
	if d := eng.testDevice(); d.Battery.Source != "ble" || d.Model.ProductID != 0x201B {
		t.Errorf("connected AirPods weren't taken from a weak broadcast: %+v (%#x)", d.Battery, d.Model.ProductID)
	}
	// but not one weaker than any signal from the same room.
	eng2, _ := newPhoneEngine(t)
	eng2.handleEvent(connected("Alex's AirPods", 0))
	ad(eng2, "4A:11:22:33:44:55", -95, 0x201B)
	if d := eng2.testDevice(); d.Battery.Source != "" {
		t.Errorf("a -95 dBm broadcast was taken: %+v", d.Battery)
	}

	// The model is a guess: stronger AirPods of another model nearby mean
	// the weak ones may be someone else's.
	eng3, store3 := newPhoneEngine(t)
	if err := store3.Update(func(s *Settings) { s.RSSIThreshold = -40 }); err != nil {
		t.Fatal(err)
	}
	ad(eng3, "5B:11:22:33:44:55", -50, 0x2014) // too weak for the threshold: not taken
	eng3.handleEvent(connected("Alex's AirPods", 0))
	ad(eng3, "4A:11:22:33:44:55", -75, 0x201B)
	if d := eng3.testDevice(); d.Battery.Source != "" || d.ModelSource != "name" {
		t.Errorf("weaker AirPods were taken next to stronger ones of another model: %+v (%s)", d.Battery, d.ModelSource)
	}
}
