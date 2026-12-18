package core

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

// recBackend records notifications on top of the demo backend.
type recBackend struct {
	*demo.Backend
	mu    sync.Mutex
	notes []platform.Notification
}

func (r *recBackend) Notify(n platform.Notification) error {
	r.mu.Lock()
	r.notes = append(r.notes, n)
	r.mu.Unlock()
	return nil
}

func (r *recBackend) notifications() []platform.Notification {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]platform.Notification(nil), r.notes...)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestEngineWithDemoDevice(t *testing.T) {
	be := &recBackend{Backend: demo.New(nil)}
	eng := NewEngine(be, NewSettingsStore(""), nil, "test")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go eng.Run(ctx)

	waitFor(t, "AAP battery", func() bool {
		s := eng.State()
		return s.Device != nil && s.Device.AAP == AAPConnected && s.Device.Battery.Source == "aap"
	})
	s := eng.State()
	d := s.Device
	if d.Model.ProductID != 0x2024 || d.ModelSource != "did" {
		t.Errorf("model = %+v (%s)", d.Model.Name, d.ModelSource)
	}
	if d.Battery.Left.Level != 92 || d.Battery.Right.Level != 87 || d.Battery.Case.Level != 64 || !d.Battery.Case.Charging {
		t.Errorf("battery = %+v", d.Battery)
	}
	waitFor(t, "device info", func() bool {
		s := eng.State()
		return s.Device.Info != nil && s.Device.Info.ModelNumber == "A3048" && s.Device.Controls.ListeningMode == "anc"
	})

	// Noise control round trip.
	if err := eng.Command(ctx, "setListeningMode", json.RawMessage(`{"mode":"transparency"}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "transparency", func() bool { return eng.State().Device.Controls.ListeningMode == "transparency" })
	if err := eng.Command(ctx, "setListeningCycle", json.RawMessage(`{"modes":["anc"]}`)); ErrorCode(err) != "cycle-min" {
		t.Errorf("cycle with one mode: %v", err)
	}
	if err := eng.Command(ctx, "setControl", json.RawMessage(`{"control":"conversationAwareness","value":false}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "CA off", func() bool {
		c := eng.State().Device.Controls.ConversationAwareness
		return c != nil && !*c
	})

	// Automatic ear detection: remove one AirPod -> pause, put it back -> resume.
	if !be.Playing() {
		t.Fatal("demo media should start playing")
	}
	if err := eng.Command(ctx, "demo", json.RawMessage(`{"action":"remove-left"}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "pause", func() bool { return !be.Playing() })
	if err := eng.Command(ctx, "demo", json.RawMessage(`{"action":"insert-left"}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "resume", func() bool { return be.Playing() })

	// Low battery notification.
	if err := eng.Command(ctx, "demo", json.RawMessage(`{"action":"low-battery"}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "low battery notification", func() bool {
		for _, n := range be.notifications() {
			if n.Tag == "battery" && strings.Contains(n.Body, "9%") {
				return true
			}
		}
		return false
	})

	// Rename.
	if err := eng.Command(ctx, "rename", json.RawMessage(`{"name":"Test Pods"}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "rename", func() bool {
		d := eng.State().Device
		return d.Name == "Test Pods" && d.Info != nil && d.Info.Name == "Test Pods"
	})

	// Settings patch and language resolution.
	if _, err := eng.PatchSettings([]byte(`{"language":"ru","lowBatteryLevel":99}`)); err != nil {
		t.Fatal(err)
	}
	s = eng.State()
	if s.Language != "ru" || s.Settings.LowBatteryLevel != 50 {
		t.Errorf("language=%s level=%d", s.Language, s.Settings.LowBatteryLevel)
	}

	// Unknown commands and disallowed URLs are rejected.
	if err := eng.Command(ctx, "nope", nil); ErrorCode(err) != "invalid" {
		t.Errorf("unknown command: %v", err)
	}
	if err := eng.Command(ctx, "openURL", json.RawMessage(`{"url":"https://evil.example"}`)); err == nil {
		t.Error("disallowed URL accepted")
	}

	// Disconnect.
	if err := eng.Command(ctx, "disconnect", json.RawMessage(`{"address":"`+demo.Address+`"}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "disconnect", func() bool {
		d := eng.State().Device
		return d != nil && !d.Connected && d.AAP == AAPUnavailable
	})
	if _, err := json.Marshal(eng.State()); err != nil {
		t.Fatal(err)
	}
}

func TestURLAllowed(t *testing.T) {
	for _, u := range []string{KofiURL, BuyMeCoffeeURL, DonationAlerts, RepoURL, RepoURL + "/issues", "settings:bluetooth"} {
		if !URLAllowed(u) {
			t.Errorf("%s should be allowed", u)
		}
	}
	for _, u := range []string{"https://github.com/AristarhUcolov/SyncPodsEvil", "javascript:alert(1)", "file:///etc/passwd", ""} {
		if URLAllowed(u) {
			t.Errorf("%s should be rejected", u)
		}
	}
}
