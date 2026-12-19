package core

import (
	"sync"
	"testing"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

// driverBackend is the demo backend whose control channel depends on a
// driver, as on Windows.
type driverBackend struct {
	*demo.Backend
	mu        sync.Mutex
	installed bool
}

func (b *driverBackend) Caps() platform.Caps {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.Backend.Caps()
	c.AAP, c.AAPNote = b.installed, ""
	if !b.installed {
		c.AAPNote = "windows"
	}
	return c
}

func (b *driverBackend) install(on bool) {
	b.mu.Lock()
	b.installed = on
	b.mu.Unlock()
}

// TestDriverWhileConnected: installing the driver opens the channel to the
// AirPods that are already connected; removing it closes the channel.
func TestDriverWhileConnected(t *testing.T) {
	be := &driverBackend{Backend: demo.New(nil)}
	eng := NewEngine(be, NewSettingsStore(t.TempDir()), nil, "test")
	eng.handleEvent(connected("Alex's AirPods", 0x201B))
	if d := eng.testDevice(); d.AAP != AAPUnavailable {
		t.Fatalf("control channel %q without the driver", d.AAP)
	}

	be.install(true)
	eng.handleEvent(platform.CapsChanged{})
	if d := eng.testDevice(); d.AAP == AAPUnavailable {
		t.Fatal("the channel did not start when the driver arrived")
	}

	// Another capability change must not restart a running channel.
	eng.mu.Lock()
	first := eng.session
	eng.mu.Unlock()
	eng.handleEvent(platform.CapsChanged{})
	eng.mu.Lock()
	same := eng.session == first
	eng.mu.Unlock()
	if !same {
		t.Error("a capability change restarted the running channel")
	}

	be.install(false)
	eng.handleEvent(platform.CapsChanged{})
	eng.mu.Lock()
	session := eng.session
	eng.mu.Unlock()
	if d := eng.testDevice(); d.AAP != AAPUnavailable || session != nil {
		t.Errorf("after removing the driver: channel %q, session %v", d.AAP, session != nil)
	}
}
