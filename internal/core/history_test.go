package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

const worn = hfEarKnown | hfLeftInEar | hfRightInEar

func hs(t int64, l, r int, f int) histSample {
	return histSample{T: t, L: l, R: r, C: -1, S: -1, F: f}
}

func TestHistoryAdd(t *testing.T) {
	h := loadHistory("")
	const a = "AA:BB:CC:DD:EE:FF"
	t0 := int64(1_800_000_000)
	if !h.add(a, 0x2014, hs(t0, 90, 90, worn)) {
		t.Fatal("first sample not stored")
	}
	if h.add(a, 0x2014, hs(t0+60, 90, 90, worn)) {
		t.Error("an unchanged sample before the heartbeat must be skipped")
	}
	if !h.add(a, 0x2014, hs(t0+20, 80, 90, worn)) {
		t.Error("a change must count")
	}
	if got := h.devices[a].Samples; len(got) != 1 || got[0].T != t0 || got[0].L != 80 {
		t.Errorf("a change within a minute must update the last sample and keep its time: %+v", got)
	}
	if !h.add(a, 0x2014, hs(t0+120, 70, 90, worn)) || len(h.devices[a].Samples) != 2 {
		t.Error("a later change must add a sample")
	}
	if !h.add(a, 0x2014, hs(t0+120+601, 70, 90, worn)) || len(h.devices[a].Samples) != 3 {
		t.Error("the heartbeat must add a sample")
	}
	if h.add(a, 0x2014, hs(t0, 10, 10, worn)) {
		t.Error("a sample from the past must be ignored")
	}

	// Old samples go.
	h.add(a, 0x2014, hs(t0+int64(historyKeep/time.Second)+1000, 60, 60, worn))
	if s := h.devices[a].Samples; len(s) != 1 || s[0].L != 60 {
		t.Errorf("samples older than the keep time must be dropped: %+v", s)
	}

	// Only the most recent devices are kept.
	for i, addr := range []string{"1", "2", "3", "4", "5"} {
		h.add(addr, 0, hs(t0+int64(historyKeep/time.Second)+int64(1000+i), 50, 50, 0))
	}
	if len(h.devices) != historyMaxDevs {
		t.Errorf("devices kept: %d", len(h.devices))
	}
	if h.devices[a] != nil || h.devices["1"] != nil || h.devices["5"] == nil {
		t.Error("the devices seen longest ago must go first")
	}
}

func TestHistoryJSON(t *testing.T) {
	dir := t.TempDir()
	h := loadHistory(dir)
	h.add("A", 0x2024, histSample{T: 100, L: 50, R: 49, C: 80, S: -1, F: hfCaseCharging})
	b, seq := h.snapshot(time.Now(), true)
	if b == nil {
		t.Fatal("nothing to save")
	}
	if err := h.write(b, seq); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "history.json"))
	if want := `{"devices":{"A":{"productId":8228,"samples":[[100,50,49,80,-1,4]]}}}`; string(raw) != want {
		t.Errorf("saved %s, want %s", raw, want)
	}
	if b, _ := h.snapshot(time.Now(), true); b != nil {
		t.Error("an unchanged history must not be saved again")
	}
	h2 := loadHistory(dir)
	if s := h2.devices["A"].Samples; len(s) != 1 || s[0] != (histSample{T: 100, L: 50, R: 49, C: 80, S: -1, F: hfCaseCharging}) {
		t.Errorf("loaded %+v", s)
	}
	var short histSample
	if err := json.Unmarshal([]byte(`[5,10]`), &short); err != nil || short.R != -1 || short.S != -1 {
		t.Errorf("a short sample must leave the rest unknown: %+v, %v", short, err)
	}

	// A snapshot not written yet (queued) is saved again at exit, and the
	// older one, written late, doesn't replace it.
	h.add("A", 0x2024, histSample{T: 200, L: 40, R: 39, C: 80, S: -1})
	late, lateSeq := h.snapshot(time.Now().Add(time.Hour), false)
	if late == nil {
		t.Fatal("no periodic snapshot")
	}
	h.add("A", 0x2024, histSample{T: 300, L: 30, R: 29, C: 80, S: -1})
	exit, exitSeq := h.snapshot(time.Now(), true)
	if exit == nil {
		t.Fatal("no snapshot at exit")
	}
	if err := h.write(exit, exitSeq); err != nil {
		t.Fatal(err)
	}
	if err := h.write(late, lateSeq); err != nil {
		t.Fatal(err)
	}
	if n := len(loadHistory(dir).devices["A"].Samples); n != 3 {
		t.Errorf("after a late write: %d samples on disk, want 3", n)
	}
	if b, _ := h.snapshot(time.Now(), true); b != nil {
		t.Error("everything is on disk: nothing to save at exit")
	}
}

func TestSampleFrom(t *testing.T) {
	b := unknownBattery()
	b.Left = BatteryPart{Level: 70, Available: true}
	b.Right = BatteryPart{Level: 60, Available: true, Charging: true}
	s := sampleFrom(time.Unix(10, 0), b, Ear{Known: true, Sided: true, Left: EarIn, Right: EarCase})
	if s.L != 70 || s.R != 60 || s.C != -1 || s.F != hfRightCharging|hfEarKnown|hfLeftInEar {
		t.Errorf("sample %+v", s)
	}
	s = sampleFrom(time.Unix(10, 0), b, Ear{Known: true, Count: 1})
	if s.inUse(partLeft) || s.inUse(partRight) {
		t.Error("with one pod worn but unknown which, neither counts as worn")
	}
	if !sampleFrom(time.Unix(10, 0), b, unknownEar()).inUse(partLeft) {
		t.Error("without ear detection every moment counts")
	}
}

func TestTimeLeft(t *testing.T) {
	// One hour worn, losing 1% every 4 minutes (15% an hour), with a
	// break out of the ears, a gap and a charge that must not count.
	var s []histSample
	t0 := int64(1_800_000_000)
	for i := 0; i <= 15; i++ {
		s = append(s, hs(t0+int64(i)*240, 100-i, 100-2*i, worn))
	}
	t1 := t0 + 15*240
	s = append(s,
		hs(t1+1, 85, 70, hfEarKnown),     // taken out of the ears
		hs(t1+1200, 84, 69, hfEarKnown),  // slow drain, not worn
		hs(t1+1200+3600, 100, 100, worn), // after a gap
		hs(t1+1200+3600+60, 100, 100, worn|hfLeftCharging|hfRightCharging),
	)
	rate, ok := drainPerHour(s, partLeft)
	if !ok || rate < 14.9 || rate > 15.1 {
		t.Fatalf("left drain %.2f %%/h, %v", rate, ok)
	}
	if r, _ := drainPerHour(s, partRight); r < 29.9 || r > 30.1 {
		t.Errorf("right drain %.2f %%/h", r)
	}
	b := unknownBattery()
	b.Left = BatteryPart{Level: 60, Available: true}
	b.Right = BatteryPart{Level: 60, Available: true, Charging: true}
	tl := estimateTimeLeft(s, b)
	if tl == nil || tl.Left != 240 || tl.Right != 0 {
		t.Errorf("time left %+v, want 240 min left and nothing right (charging)", tl)
	}
	if estimateTimeLeft(s[:5], b) != nil {
		t.Error("16 minutes of history must not give an estimate")
	}
}

func TestDemoHistory(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.Local)
	d := demoHistory(now, 0x2024)
	if len(d.Samples) < 100 {
		t.Fatalf("only %d samples", len(d.Samples))
	}
	for i, s := range d.Samples {
		if s.T >= now.Unix() || (i > 0 && s.T < d.Samples[i-1].T) {
			t.Fatalf("sample %d out of order or in the future", i)
		}
		if s.L < 0 || s.L > 100 || s.R < 0 || s.R > 100 {
			t.Fatalf("sample %d has levels %d/%d", i, s.L, s.R)
		}
	}
	b := unknownBattery()
	b.Left = BatteryPart{Level: 80, Available: true}
	if tl := estimateTimeLeft(d.Samples, b); tl == nil || tl.Left < 300 || tl.Left > 420 {
		t.Errorf("demo estimate %+v, want about 5½ to 6 hours", tl)
	}
}

func TestEngineRecordsHistory(t *testing.T) {
	dir := t.TempDir()
	eng := NewEngine(demo.New(nil), NewSettingsStore(dir), nil, "test")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { eng.Run(ctx); close(done) }()
	waitFor(t, "a time-left estimate from the demo history", func() bool {
		s := eng.State()
		return s.Device != nil && s.Device.TimeLeft != nil && s.Device.TimeLeft.Left > 0
	})
	if v := eng.History(); len(v.Samples) < 100 || v.ProductID != 0x2024 || v.GapSec != 900 {
		t.Errorf("history: %d samples, product %#x, gap %d", len(v.Samples), v.ProductID, v.GapSec)
	}
	cancel()
	<-done
	if _, err := os.Stat(filepath.Join(dir, "history.json")); err != nil {
		t.Errorf("history not saved at shutdown: %v", err)
	}
}
