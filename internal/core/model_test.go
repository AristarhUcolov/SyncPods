package core

import (
	"testing"

	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

// TestRememberedModel: Windows reports AirPods without a product ID. The
// model the AirPods reported last time is used again at the next start
// instead of a guess from the name, and a guess never replaces it.
func TestRememberedModel(t *testing.T) {
	store := NewSettingsStore(t.TempDir())
	eng := NewEngine(demo.New(nil), store, nil, "test")
	const addr = "AA:BB:CC:DD:EE:FF"
	dev := platform.Device{Address: addr, Name: "Alex's AirPods", Apple: true, Audio: true}
	// The engine isn't running: do the settings writes it queued.
	flush := func() {
		for {
			select {
			case f := <-eng.actions:
				f()
			default:
				return
			}
		}
	}
	selectDev := func() (uint16, string) {
		eng.mu.Lock()
		defer eng.mu.Unlock()
		eng.dev = nil
		eng.selectDeviceLocked(dev, store.Get())
		return eng.dev.Model.ProductID, eng.dev.ModelSource
	}
	setModel := func(pid uint16, source string) {
		eng.mu.Lock()
		eng.dev.Model, eng.dev.ModelSource = models.LookupOrUnknown(pid), source
		eng.rememberLocked()
		eng.mu.Unlock()
		flush()
	}
	remembered := func() (uint16, string) {
		ld := store.Get().LastDevice
		if ld == nil {
			return 0, ""
		}
		return ld.ProductID, ld.ModelSource
	}

	// Settings from an older version don't say where the model came from:
	// it may be a guess, so the name decides.
	if err := store.Update(func(s *Settings) { s.LastDevice = &LastDevice{Address: addr, ProductID: 0x200F} }); err != nil {
		t.Fatal(err)
	}
	if pid, src := selectDev(); pid != 0x200F || src != "name" {
		t.Errorf("old settings: model %#x from %q, want the guess from the name", pid, src)
	}
	flush()

	// The AirPods report their model in a broadcast; it's remembered.
	setModel(0x201B, "ble")
	if pid, src := remembered(); pid != 0x201B || src != "ble" {
		t.Errorf("remembered %#x from %q, want 0x201b from the broadcast", pid, src)
	}

	// The next start uses it right away.
	if pid, src := selectDev(); pid != 0x201B || src != "remembered" {
		t.Errorf("next start: model %#x from %q, want the remembered 0x201b", pid, src)
	}
	flush()
	if pid, _ := remembered(); pid != 0x201B {
		t.Errorf("selecting the device forgot the model: %#x", pid)
	}

	// A guess from the name (or the user's choice) never replaces it.
	setModel(0x200F, "name")
	setModel(0x2014, "override")
	if pid, src := remembered(); pid != 0x201B || !modelReported(src) {
		t.Errorf("after guesses: remembered %#x from %q, want 0x201b", pid, src)
	}

	// Choosing a model by hand and undoing it brings the reported one back,
	// not the one just chosen.
	if pid, _ := selectDev(); pid != 0x201B {
		t.Fatalf("model %#x before choosing", pid)
	}
	for _, c := range []struct {
		patch string
		pid   uint16
		src   string
	}{{`{"modelOverride":8212}`, 0x2014, "override"}, {`{"modelOverride":0}`, 0x201B, "remembered"}} {
		if _, err := eng.PatchSettings([]byte(c.patch)); err != nil {
			t.Fatal(err)
		}
		flush()
		eng.mu.Lock()
		pid, src := eng.dev.Model.ProductID, eng.dev.ModelSource
		eng.mu.Unlock()
		if pid != c.pid || src != c.src {
			t.Errorf("after %s: model %#x from %q, want %#x from %q", c.patch, pid, src, c.pid, c.src)
		}
	}

	// Another device doesn't get it.
	other := dev
	other.Address = "11:22:33:44:55:66"
	eng.mu.Lock()
	eng.dev = nil
	eng.selectDeviceLocked(other, store.Get())
	src := eng.dev.ModelSource
	eng.mu.Unlock()
	if src != "name" {
		t.Errorf("another device: model from %q, want the name", src)
	}
}
