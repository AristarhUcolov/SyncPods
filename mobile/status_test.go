package mobile

import (
	"encoding/json"
	"testing"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/models"
)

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
