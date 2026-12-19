package mobile

import (
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// TestDeviceID: the Device ID record Android reads after the AirPods
// connected goes out with every later report of the device.
func TestDeviceID(t *testing.T) {
	b := newBackend(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	next := func() platform.Device {
		t.Helper()
		select {
		case ev := <-b.in:
			return ev.(platform.Device)
		default:
			t.Fatal("no event")
			return platform.Device{}
		}
	}
	const addr = "aa:bb:cc:dd:ee:ff"

	b.onDevice(addr, "Alex's AirPods", true, true, true, false)
	if d := next(); d.ProductID != 0 || !d.Apple || !d.Connected {
		t.Fatalf("first report = %+v", d)
	}
	b.onDeviceID(addr, 1, 0x004C, 0x201B)
	if d := next(); d.ProductID != 0x201B || !d.Connected || d.Name != "Alex's AirPods" || d.Address != "AA:BB:CC:DD:EE:FF" {
		t.Errorf("after the record = %+v", d)
	}
	b.onDevice(addr, "Alex's AirPods", false, true, true, false)
	if d := next(); d.ProductID != 0x201B || d.Connected {
		t.Errorf("later report = %+v", d)
	}

	// A renamed device is still Apple's when the record says so.
	b.onDevice("11:22:33:44:55:66", "Headphones", true, true, true, false)
	if d := next(); d.Apple {
		t.Fatalf("headphones taken for Apple's: %+v", d)
	}
	b.onDeviceID("11:22:33:44:55:66", 1, 0x004C, 0x2014)
	if d := next(); !d.Apple || d.ProductID != 0x2014 {
		t.Errorf("after the record = %+v", d)
	}

	// Other vendors, and USB vendor IDs, are not AirPods.
	b.onDeviceID("22:33:44:55:66:77", 1, 0x0075, 0x0100)
	b.onDeviceID(addr, 2, 0x05AC, 0x1234)
	select {
	case ev := <-b.in:
		t.Errorf("unexpected event %#v", ev)
	default:
	}
}

func TestBuildStatus(t *testing.T) {
	part := func(level int, charging bool) core.BatteryPart {
		return core.BatteryPart{Level: level, Charging: charging, Available: true}
	}
	none := core.BatteryPart{Level: -1}

	s := buildStatus(core.State{Language: "en"}, "")
	if s.Device || s.Title != "No AirPods" || s.Text != "" || len(s.Parts) != 0 {
		t.Errorf("no device: %+v", s)
	}

	pods := &core.Device{
		Name: "Artur's AirPods Pro", Connected: true,
		Battery: core.Battery{Left: part(80, false), Right: part(75, true), Case: none, Single: none},
	}
	s = buildStatus(core.State{Language: "ru", Device: pods}, "Л 80% · П 75% ⚡")
	if !s.Device || !s.Connected || s.Title != "Artur's AirPods Pro" || s.Text != "Л 80% · П 75% ⚡" {
		t.Errorf("connected: %+v", s)
	}
	want := []statusPart{{Label: "Левый", Level: 80}, {Label: "Правый", Level: 75, Charging: true}}
	if len(s.Parts) != len(want) {
		t.Fatalf("connected parts: %+v", s.Parts)
	}
	for i := range want {
		if s.Parts[i] != want[i] {
			t.Errorf("part %d: got %+v, want %+v", i, s.Parts[i], want[i])
		}
	}

	away := *pods
	away.Connected = false
	s = buildStatus(core.State{Language: "en", Device: &away}, "L 80%")
	if !s.Device || s.Connected || s.Text != "Not connected" || len(s.Parts) != 0 {
		t.Errorf("away: %+v", s)
	}

	maxPods := &core.Device{
		Model: models.Model{Name: "AirPods Max", Caps: models.Caps{SingleBattery: true}}, Nearby: true,
		Battery: core.Battery{Single: part(55, false), Left: none, Right: none, Case: none},
	}
	s = buildStatus(core.State{Language: "en", Device: maxPods}, "Battery 55%")
	if s.Title != "AirPods Max" || len(s.Parts) != 1 || s.Parts[0] != (statusPart{Label: "Battery", Level: 55}) {
		t.Errorf("single battery: %+v", s)
	}

	// The Kotlin side reads these names.
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	const wantJSON = `{"device":true,"connected":false,"title":"AirPods Max","text":"Battery 55%",` +
		`"parts":[{"label":"Battery","level":55,"charging":false}]}`
	if string(b) != wantJSON {
		t.Errorf("json:\n got %s\nwant %s", b, wantJSON)
	}
}

func TestBuildStatusNoise(t *testing.T) {
	yes := true
	pods := &core.Device{
		Name: "AirPods Pro", Connected: true, AAP: core.AAPConnected,
		Model:    models.Model{Name: "AirPods Pro 2", Caps: models.Caps{ANC: true, Transparency: true, Adaptive: true}},
		Battery:  core.Battery{Left: core.BatteryPart{Level: -1}, Right: core.BatteryPart{Level: -1}, Case: core.BatteryPart{Level: -1}, Single: core.BatteryPart{Level: -1}},
		Controls: core.Controls{ListeningMode: "adaptive"},
	}
	s := buildStatus(core.State{Language: "ru", Device: pods}, "")
	if s.Noise == nil || s.Noise.Mode != "adaptive" {
		t.Fatalf("noise: %+v", s.Noise)
	}
	want := []statusMode{{"transparency", "Прозрачность"}, {"adaptive", "Адаптивный"}, {"anc", "Шумоподавление"}}
	if len(s.Noise.Modes) != len(want) {
		t.Fatalf("modes: %+v", s.Noise.Modes)
	}
	for i := range want {
		if s.Noise.Modes[i] != want[i] {
			t.Errorf("mode %d: got %+v, want %+v", i, s.Noise.Modes[i], want[i])
		}
	}

	// Off joins once the AirPods allow it.
	pods.Controls.AllowOff = &yes
	if s := buildStatus(core.State{Language: "en", Device: pods}, ""); len(s.Noise.Modes) != 4 || s.Noise.Modes[0].ID != "off" {
		t.Errorf("with off: %+v", s.Noise.Modes)
	}

	// No buttons without the control channel, when not connected, or for
	// AirPods without noise control.
	for name, change := range map[string]func(d *core.Device){
		"no AAP":        func(d *core.Device) { d.AAP = core.AAPUnavailable },
		"not connected": func(d *core.Device) { d.Connected = false; d.Nearby = true },
		"no modes":      func(d *core.Device) { d.Model.Caps = models.Caps{} },
	} {
		d := *pods
		change(&d)
		if s := buildStatus(core.State{Language: "en", Device: &d}, ""); s.Noise != nil {
			t.Errorf("%s: noise %+v", name, s.Noise)
		}
	}
}
