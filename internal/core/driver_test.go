package core

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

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

// TestDriverSetupSteps walks the simulated driver setup: the control channel
// closes while the driver is replaced and opens again once it works, and a
// step that can't run says why.
func TestDriverSetupSteps(t *testing.T) {
	be := demo.New(nil)
	be.DriverDelay = 10 * time.Millisecond
	eng := NewEngine(be, NewSettingsStore(t.TempDir()), nil, "test")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go eng.Run(ctx)
	waitFor(t, "control channel", func() bool { d := eng.testDevice(); return d.AAP == AAPConnected })

	if d := eng.State().Driver; d == nil || !d.Installed || !d.TestMode || d.SecureBoot != "off" {
		t.Fatalf("driver state %+v", d)
	}
	step := func(name string) error {
		return eng.Command(ctx, "driver", json.RawMessage(`{"step":"`+name+`"}`))
	}
	finished := func(name string) *DriverState {
		t.Helper()
		var d *DriverState
		waitFor(t, name, func() bool { d = eng.State().Driver; return d.Busy == "" && d.Done == name })
		return d
	}
	if err := step("format"); ErrorCode(err) != "invalid" {
		t.Errorf("unknown step: %v", err)
	}

	// Removing: the channel closes at once, and a second step must wait.
	if err := step("remove"); err != nil {
		t.Fatal(err)
	}
	if d := eng.testDevice(); d.AAP != AAPUnavailable {
		t.Errorf("channel %q while the driver is removed", d.AAP)
	}
	if err := step("install"); ErrorCode(err) != "busy" {
		t.Errorf("second step: %v", err)
	}
	d := finished("remove")
	if d.Error != "" || d.Installed || d.Restart != "testmode-off" || eng.State().Caps.AAP {
		t.Errorf("after removing: %+v, control channel %v", d, eng.State().Caps.AAP)
	}

	// Test mode is still on until the restart: installing works again.
	if err := step("install"); err != nil {
		t.Fatal(err)
	}
	if d := finished("install"); d.Error != "" || !d.Installed {
		t.Errorf("after installing: %+v", d)
	}
	waitFor(t, "control channel again", func() bool { d := eng.testDevice(); return d.AAP == AAPConnected })

	// Removed and restarted: no test mode, so no install. Secure Boot on: no
	// test mode either.
	for _, s := range []string{"remove", "restart", "install"} {
		if err := step(s); err != nil {
			t.Fatal(err)
		}
		finished(s)
	}
	if d := eng.State().Driver; d.Error != "test-mode" || d.TestMode || d.Restart != "" {
		t.Errorf("install without test mode: %+v", d)
	}
	for _, s := range []string{"firmware", "testmode"} {
		if err := step(s); err != nil {
			t.Fatal(err)
		}
		finished(s)
	}
	if d := eng.State().Driver; d.Error != "secure-boot" || d.SecureBoot != "on" {
		t.Errorf("test mode with Secure Boot on: %+v", d)
	}
}
