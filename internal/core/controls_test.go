package core

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

func TestNewControlsWithDemoDevice(t *testing.T) {
	eng := NewEngine(demo.New(nil), NewSettingsStore(""), nil, "test")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go eng.Run(ctx)

	ctl := func() Controls {
		if d := eng.State().Device; d != nil {
			return d.Controls
		}
		return Controls{}
	}
	is := func(p *bool, want bool) bool { return p != nil && *p == want }
	waitFor(t, "reported settings", func() bool {
		c := ctl()
		return is(c.HangUpOnce, false) && is(c.SleepDetection, true) && is(c.ChargeLimit, true) &&
			c.EQ != nil && *c.EQ == (aap.CustomEQ{On: true, Low: 60, Mid: 50, High: 55})
	})

	cmd := func(name, args string) error { return eng.Command(ctx, name, json.RawMessage(args)) }
	if err := cmd("setControl", `{"control":"hangUpOnce","value":true}`); err != nil {
		t.Fatal(err)
	}
	if err := cmd("setControl", `{"control":"sleepDetection","value":false}`); err != nil {
		t.Fatal(err)
	}
	if err := cmd("setControl", `{"control":"chargeLimit","value":false}`); err != nil {
		t.Fatal(err)
	}
	if err := cmd("setEQ", `{"on":false,"low":70,"mid":40,"high":55}`); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "changed settings", func() bool {
		c := ctl()
		return is(c.HangUpOnce, true) && is(c.SleepDetection, false) && is(c.ChargeLimit, false) &&
			c.EQ != nil && *c.EQ == (aap.CustomEQ{Low: 70, Mid: 40, High: 55})
	})

	// Without the control channel, the key from the AirPods still gives 1%
	// levels from their broadcasts.
	if err := cmd("disconnect", `{"address":"`+demo.Address+`"}`); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "exact broadcast battery", func() bool {
		d := eng.State().Device
		return d != nil && d.AAP != AAPConnected && d.Battery.Source == "ble-exact" &&
			d.Battery.Left.Level == 92 && d.Battery.Right.Level == 87 && d.Battery.Case.Level == 64 && d.Battery.Case.Charging
	})
	waitFor(t, "remembered keys", func() bool {
		ld := eng.store.Get().LastDevice
		return ld != nil && ld.EncKey != "" && ld.IRK != "" && eng.State().KeyCode != ""
	})

	for _, bad := range []struct{ name, args string }{
		{"setControl", `{"control":"hangUpOnce","value":2}`},
		{"setEQ", `{"on":true,"low":101,"mid":50,"high":50}`},
		{"setEQ", `{"on":true,"low":-1,"mid":50,"high":50}`},
		{"setEQ", `[1]`},
	} {
		if err := cmd(bad.name, bad.args); ErrorCode(err) != "invalid" {
			t.Errorf("%s %s: %v", bad.name, bad.args, err)
		}
	}
}

func TestOptimizedChargingAndModelNumber(t *testing.T) {
	e := NewEngine(demo.New(nil), NewSettingsStore(""), nil, "test")
	s := &aapSession{}
	e.session = s
	e.dev = &Device{Model: models.Unknown(0), ModelSource: "unknown", Battery: unknownBattery(), Ear: unknownEar()}

	e.onAAP(s, aap.BatteryEvent{Entries: []aap.BatteryEntry{
		{Component: aap.ComponentCase, Level: 80, Status: aap.BatteryOptimized},
		{Component: aap.ComponentLeft, Level: 50, Status: aap.BatteryDischarging},
	}})
	b := e.dev.Battery
	if !b.Case.Charging || !b.Case.Optimized || !b.Case.Available || b.Case.Level != 80 {
		t.Errorf("case = %+v", b.Case)
	}
	if b.Left.Charging || b.Left.Optimized {
		t.Errorf("left = %+v", b.Left)
	}

	// A model number identifies AirPods the product ID didn't.
	e.onAAP(s, aap.InfoEvent{Info: aap.DeviceInfo{Name: "Pods", ModelNumber: "A2084"}})
	if e.dev.Model.ProductID != 0x200E || e.dev.ModelSource != "number" {
		t.Errorf("model = %s (%s)", e.dev.Model.Name, e.dev.ModelSource)
	}
	// ...but never overrides the product ID itself or the user's choice.
	pro2, _ := models.Lookup(0x2014)
	e.dev.Model, e.dev.ModelSource = pro2, "did"
	e.refineModelByNumberLocked(Settings{})
	if e.dev.Model.ProductID != 0x2014 {
		t.Errorf("number replaced the product ID: %s", e.dev.Model.Name)
	}
	e.dev.Model, e.dev.ModelSource = models.Unknown(0), "unknown"
	e.refineModelByNumberLocked(Settings{ModelOverride: 0x2027})
	if e.dev.ModelSource != "unknown" {
		t.Errorf("number replaced the override: %s", e.dev.ModelSource)
	}
	if _, ok := models.LookupNumber(" a3048 "); !ok {
		t.Error("lower-case model number not found")
	}
	if _, ok := models.LookupNumber("A0000"); ok {
		t.Error("unknown model number found")
	}
}

// AirPods report the case as disconnected while both are out of it: its
// last level stays, marked, for the UI alone.
func TestCaseLastKnown(t *testing.T) {
	e := NewEngine(demo.New(nil), NewSettingsStore(""), nil, "test")
	s := &aapSession{}
	e.session = s
	e.dev = &Device{Model: models.LookupOrUnknown(0x201B), ModelSource: "did", Battery: unknownBattery(), Ear: unknownEar()}
	report := func(level int, status aap.BatteryStatus) {
		e.onAAP(s, aap.BatteryEvent{Entries: []aap.BatteryEntry{
			{Component: aap.ComponentLeft, Level: 70, Status: aap.BatteryDischarging},
			{Component: aap.ComponentRight, Level: 80, Status: aap.BatteryDischarging},
			{Component: aap.ComponentCase, Level: level, Status: status},
		}})
	}

	// A case never seen stays unknown.
	report(0, aap.BatteryDisconnected)
	if c := e.dev.Battery.Case; c.Available || c.LastKnown {
		t.Errorf("unseen case = %+v", c)
	}

	report(45, aap.BatteryDischarging)
	seen := e.dev.Battery.Updated
	for i := 0; i < 2; i++ {
		report(0, aap.BatteryDisconnected)
		if c := e.dev.Battery.Case; c.Available || !c.LastKnown || c.Level != 45 || !c.Seen.Equal(seen) {
			t.Fatalf("case after both left it (report %d) = %+v", i+1, c)
		}
	}
	if got := batterySummary("en", e.dev.Battery, e.dev.Model); got != "L 70% · R 80%" {
		t.Errorf("summary = %q", got)
	}
	if smp := sampleFrom(time.Now(), e.dev.Battery, Ear{}); smp.C != -1 {
		t.Errorf("history keeps the case at %d", smp.C)
	}

	report(44, aap.BatteryCharging)
	if c := e.dev.Battery.Case; !c.Available || c.LastKnown || c.Level != 44 || !c.Seen.IsZero() || !c.Charging {
		t.Errorf("case back in use = %+v", c)
	}
}

func TestKeyCodes(t *testing.T) {
	ld := &LastDevice{Address: "AC:DE:48:00:11:22", IRK: "1f6c2b9a5503e17d42b80c916e27d438", EncKey: "a4197c02d85e33b1600fe94a872dc516"}
	code := ld.KeyCode()
	if code != "SPK1-ACDE48001122-1f6c2b9a5503e17d42b80c916e27d438-a4197c02d85e33b1600fe94a872dc516" {
		t.Fatalf("code = %s", code)
	}
	k, err := ParseKeyCode("  spk1-acde48001122-1F6C2B9A5503E17D42B80C916E27D438-\na4197c02d85e33b1600fe94a872dc516 ")
	if err != nil || k.Address != "AC:DE:48:00:11:22" || len(k.IRK) != 16 || len(k.EncKey) != 16 || k.IRK[0] != 0x1f {
		t.Fatalf("parse = %+v, %v", k, err)
	}
	if k, err := ParseKeyCode("SPK1-ACDE48001122-1f6c2b9a5503e17d42b80c916e27d438"); err != nil || k.EncKey != nil {
		t.Errorf("without encryption key = %+v, %v", k, err)
	}
	for _, bad := range []string{"", "SPK2-ACDE48001122-1f6c2b9a5503e17d42b80c916e27d438", "SPK1-ACDE4800-1f6c2b9a5503e17d42b80c916e27d438",
		"SPK1-ACDE48001122-1f6c", "SPK1-ACDE48001122-1f6c2b9a5503e17d42b80c916e27d438-zz", "SPK1-a-b-c-d"} {
		if _, err := ParseKeyCode(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if (&LastDevice{Address: "AC:DE:48:00:11:22"}).KeyCode() != "" || (*LastDevice)(nil).KeyCode() != "" {
		t.Error("code without an IRK")
	}

	// Importing makes the keys live and remembers them.
	eng := NewEngine(demo.New(nil), NewSettingsStore(""), nil, "test")
	ctx := context.Background()
	if err := eng.Command(ctx, "importKeys", json.RawMessage(`{"code":"nope"}`)); ErrorCode(err) != "keys-invalid" {
		t.Errorf("bad code: %v", err)
	}
	if err := eng.Command(ctx, "importKeys", json.RawMessage(`{"code":"`+code+`"}`)); err != nil {
		t.Fatal(err)
	}
	if s := eng.State(); s.KeyCode != code || s.Settings.LastDevice == nil || s.Settings.LastDevice.EncKey != ld.EncKey {
		t.Errorf("state after import: %q %+v", s.KeyCode, s.Settings.LastDevice)
	}
	if eng.irkAddr != "AC:DE:48:00:11:22" || len(eng.encKey) != 16 {
		t.Errorf("keys not live: %s", eng.irkAddr)
	}
}

// Samples sent before the AirPods got a stop don't turn head tracking back
// on; a stream that goes on shows.
func TestHeadSamplesAfterStop(t *testing.T) {
	e := NewEngine(demo.New(nil), NewSettingsStore(""), nil, "test")
	s := &aapSession{}
	e.session = s
	e.dev = &Device{Model: models.LookupOrUnknown(0x201B), ModelSource: "did", Battery: unknownBattery(), Ear: unknownEar()}
	sample := aap.HeadTrackingEvent{Sample: aap.HeadTracking{Orientation: [3]int16{100, 200, 300}}}

	e.headStopped = time.Now()
	e.onAAP(s, sample)
	if e.dev.HeadTracking {
		t.Error("a late sample turned head tracking on")
	}
	e.headStopped = time.Now().Add(-headStopGrace)
	e.onAAP(s, sample)
	if !e.dev.HeadTracking {
		t.Error("a stream that goes on doesn't show")
	}
}
