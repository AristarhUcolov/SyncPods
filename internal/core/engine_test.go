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

// voiceBackend records announcements and call control on top of the demo.
type voiceBackend struct {
	*demo.Backend
	mu       sync.Mutex
	spoken   []string
	answered int
	declined int
}

func (v *voiceBackend) Speak(text, lang string) error {
	v.mu.Lock()
	v.spoken = append(v.spoken, text)
	v.mu.Unlock()
	return nil
}

func (v *voiceBackend) AnswerCall() error {
	v.mu.Lock()
	v.answered++
	v.mu.Unlock()
	return v.Backend.AnswerCall()
}

func (v *voiceBackend) DeclineCall() error {
	v.mu.Lock()
	v.declined++
	v.mu.Unlock()
	return v.Backend.DeclineCall()
}

func (v *voiceBackend) said(sub string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	n := 0
	for _, s := range v.spoken {
		if strings.Contains(s, sub) {
			n++
		}
	}
	return n
}

func (v *voiceBackend) calls() (answered, declined int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.answered, v.declined
}

func TestAnnouncementsAndGestures(t *testing.T) {
	be := &voiceBackend{Backend: demo.New(nil)}
	store := NewSettingsStore("")
	eng := NewEngine(be, store, nil, "test")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sub := eng.Subscribe() // an open window
	defer eng.Unsubscribe(sub)
	go eng.Run(ctx)
	if _, err := eng.PatchSettings([]byte(`{"announceMessages":true,"announceCalls":true,"headGestures":true,"experimental":true}`)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "AirPods in ears", func() bool {
		d := eng.State().Device
		return d != nil && d.AAP == AAPConnected && d.Ear.Known && d.Ear.Count == 2
	})
	demoAction := func(a string) {
		t.Helper()
		if err := eng.Command(ctx, "demo", json.RawMessage(`{"action":"`+a+`"}`)); err != nil {
			t.Fatal(a, err)
		}
	}

	// Messages are read aloud once per notification.
	demoAction("incoming-message")
	waitFor(t, "message announced", func() bool { return be.said("Alex says: Are we still meeting at six?") == 1 })
	msg := platform.Alert{Key: "k1", Kind: platform.AlertMessage, App: "Chat", Title: "Kim", Body: "Hi\nthere"}
	eng.handleEvent(msg)
	eng.handleEvent(msg) // the app updated its notification
	waitFor(t, "second message", func() bool { return be.said("Kim says: Hi there") > 0 })
	time.Sleep(150 * time.Millisecond) // speech runs on the action goroutine
	if n := be.said("Kim says: Hi there"); n != 1 {
		t.Errorf("message spoken %d times", n)
	}
	// Not while the AirPods are out of the ears.
	demoAction("remove-both")
	waitFor(t, "AirPods out", func() bool { return eng.State().Device.Ear.Count == 0 })
	eng.handleEvent(platform.Alert{Key: "k2", Kind: platform.AlertMessage, Title: "Kim", Body: "Are you there?"})
	time.Sleep(150 * time.Millisecond)
	if be.said("Are you there?") != 0 {
		t.Error("message read aloud while the AirPods were out")
	}
	demoAction("insert-both")
	waitFor(t, "AirPods in", func() bool { return eng.State().Device.Ear.Count == 2 })

	// A call: announced with the gesture hint, nod answers it.
	demoAction("incoming-call")
	waitFor(t, "gesture session", func() bool {
		s := eng.State()
		return s.Gestures != nil && !s.Gestures.Test && s.Gestures.Call == "Alex" && s.Device.HeadTracking
	})
	waitFor(t, "call announcement", func() bool { return be.said("Call from Alex. Nod to answer") == 1 })
	demoAction("nod")
	waitFor(t, "answered", func() bool { a, _ := be.calls(); return a == 1 })
	waitFor(t, "session over", func() bool { s := eng.State(); return s.Gestures == nil && !s.Device.HeadTracking })

	// Shaking declines.
	demoAction("incoming-call")
	waitFor(t, "second session", func() bool { return eng.State().Gestures != nil })
	demoAction("shake")
	waitFor(t, "declined", func() bool { _, d := be.calls(); return d == 1 })

	// A call that stops ringing ends the session.
	demoAction("incoming-call")
	waitFor(t, "third session", func() bool { return eng.State().Gestures != nil })
	demoAction("end-call")
	waitFor(t, "session ended", func() bool { return eng.State().Gestures == nil })

	// Trying gestures out reports them without touching calls.
	if err := eng.Command(ctx, "gestureTest", json.RawMessage(`{"on":true}`)); err != nil {
		t.Fatal(err)
	}
	demoAction("shake")
	deadline := time.After(5 * time.Second)
	for got := false; !got; {
		select {
		case m := <-sub.Messages:
			got = m.Event == "gesture" && strings.Contains(string(m.Data), `"shake"`) && strings.Contains(string(m.Data), `"test":true`)
		case <-deadline:
			t.Fatal("no gesture event")
		}
	}
	if s := eng.State(); s.Gestures == nil || !s.Gestures.Test {
		t.Error("test session should keep running")
	}
	if err := eng.Command(ctx, "gestureTest", json.RawMessage(`{"on":false}`)); err != nil {
		t.Fatal(err)
	}
	if a, d := be.calls(); a != 1 || d != 1 {
		t.Errorf("test gestures touched calls: %d %d", a, d)
	}
	waitFor(t, "test over", func() bool { s := eng.State(); return s.Gestures == nil && !s.Device.HeadTracking })

	// Share audio with a second pair of headphones.
	if err := eng.Command(ctx, "shareAudio", json.RawMessage(`{"with":"demo-beats"}`)); err != nil {
		t.Fatal(err)
	}
	if s := eng.State().Share; s == nil || s.AirPods != "demo-airpods" || strings.Join(s.Active, ",") != "demo-airpods,demo-beats" {
		t.Errorf("share = %+v", s)
	}
	if err := eng.Command(ctx, "stopSharing", nil); err != nil {
		t.Fatal(err)
	}
	if s := eng.State().Share; s == nil || len(s.Active) != 0 {
		t.Errorf("share after stop = %+v", s)
	}

	// New AirPods settings round trip.
	if err := eng.Command(ctx, "setControl", json.RawMessage(`{"control":"micMode","value":2}`)); err != nil {
		t.Fatal(err)
	}
	if err := eng.Command(ctx, "setControl", json.RawMessage(`{"control":"micMode","value":3}`)); ErrorCode(err) != "invalid" {
		t.Errorf("micMode 3: %v", err)
	}
	waitFor(t, "mic mode", func() bool {
		c := eng.State().Device.Controls
		return c.MicMode != nil && *c.MicMode == 2 && c.ToneVolume != nil && c.CaseSounds != nil && *c.CaseSounds
	})
}

func TestMessageText(t *testing.T) {
	long := strings.Repeat("ab ", 200)
	cases := []struct {
		a    platform.Alert
		want string
	}{
		{platform.Alert{App: "Chat", Title: "Kim", Body: "Hi"}, "Kim says: Hi"},
		{platform.Alert{App: "Chat", Title: "Kim"}, "Message from Kim"},
		{platform.Alert{App: "Mail", Body: "New offer"}, "Mail: New offer"},
		{platform.Alert{Body: "  spaced \n text "}, "spaced text"},
	}
	for _, c := range cases {
		if got := messageText("en", c.a); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.a, got, c.want)
		}
	}
	got := messageText("en", platform.Alert{Title: "Kim", Body: long})
	if n := len([]rune(got)); n > 260 || !strings.HasSuffix(got, "…") {
		t.Errorf("long message: %d runes: %q", n, got)
	}
	if got := messageText("ru", platform.Alert{Title: "Мама", Body: "Привет"}); got != "Мама пишет: Привет" {
		t.Errorf("ru: %q", got)
	}
}
