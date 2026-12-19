package core

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Battery history. SyncPods keeps about a week of battery levels for each
// device in history.json in the settings folder, for the chart on the
// Battery page and the "time left" estimate. It never leaves the device.

const (
	historyKeep      = 8 * 24 * time.Hour // samples older than this are dropped
	historyMaxLen    = 6000               // samples per device
	historyMaxDevs   = 4                  // devices kept, the most recent ones
	historyHeartbeat = 10 * time.Minute   // a sample even when nothing changed
	historyCoalesce  = time.Minute        // a change this soon updates the last sample
	historySaveEvery = 5 * time.Minute
	// historyGap: samples further apart than this belong to different
	// sessions; the chart breaks its lines there.
	historyGap = 15 * time.Minute
	// historyFresh: battery data older than this isn't recorded.
	historyFresh = 2 * time.Minute
)

// Sample flags.
const (
	hfLeftCharging = 1 << iota
	hfRightCharging
	hfCaseCharging
	hfSingleCharging
	hfLeftInEar
	hfRightInEar
	hfEarKnown
)

// Parts of a sample.
const (
	partLeft = iota
	partRight
	partCase
	partSingle
)

// histSample is the battery at one moment. Levels are 0–100, or -1 when
// unknown.
type histSample struct {
	T          int64 // Unix seconds
	L, R, C, S int
	F          int // hf* flags
}

// MarshalJSON writes a sample as a compact array: [t, l, r, c, s, flags].
func (h histSample) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf("[%d,%d,%d,%d,%d,%d]", h.T, h.L, h.R, h.C, h.S, h.F)), nil
}

func (h *histSample) UnmarshalJSON(b []byte) error {
	var v []int64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	a := [6]int64{0, -1, -1, -1, -1, 0} // missing values are unknown
	copy(a[:], v)
	h.T, h.L, h.R, h.C, h.S, h.F = a[0], int(a[1]), int(a[2]), int(a[3]), int(a[4]), int(a[5])
	return nil
}

func (h histSample) level(part int) int {
	switch part {
	case partLeft:
		return h.L
	case partRight:
		return h.R
	case partCase:
		return h.C
	default:
		return h.S
	}
}

func (h histSample) charging(part int) bool {
	return h.F&(hfLeftCharging<<part) != 0
}

// inUse reports whether the part was being worn. Without ear detection every
// moment counts.
func (h histSample) inUse(part int) bool {
	if h.F&hfEarKnown == 0 {
		return true
	}
	switch part {
	case partLeft:
		return h.F&hfLeftInEar != 0
	case partRight:
		return h.F&hfRightInEar != 0
	case partSingle:
		return h.F&(hfLeftInEar|hfRightInEar) != 0
	}
	return false
}

func (h histSample) sameAs(o histSample) bool {
	return h.L == o.L && h.R == o.R && h.C == o.C && h.S == o.S && h.F == o.F
}

func sampleFrom(now time.Time, b Battery, ear Ear) histSample {
	lvl := func(p BatteryPart) int {
		if !p.Available || p.Level < 0 || p.Level > 100 {
			return -1
		}
		return p.Level
	}
	s := histSample{T: now.Unix(), L: lvl(b.Left), R: lvl(b.Right), C: lvl(b.Case), S: lvl(b.Single)}
	for i, p := range []BatteryPart{b.Left, b.Right, b.Case, b.Single} {
		if p.Available && p.Charging {
			s.F |= hfLeftCharging << i
		}
	}
	if ear.Known {
		s.F |= hfEarKnown
		if ear.Sided {
			if ear.Left == EarIn {
				s.F |= hfLeftInEar
			}
			if ear.Right == EarIn {
				s.F |= hfRightInEar
			}
		} else if ear.Count >= 2 {
			s.F |= hfLeftInEar | hfRightInEar
		}
		// One pod worn, but which is unknown: neither side counts as worn.
	}
	return s
}

// deviceHistory is the history of one device.
type deviceHistory struct {
	ProductID uint16       `json:"productId"`
	Samples   []histSample `json:"samples"`
}

func (d *deviceHistory) last() int64 {
	if len(d.Samples) == 0 {
		return 0
	}
	return d.Samples[len(d.Samples)-1].T
}

type historyFile struct {
	Devices map[string]*deviceHistory `json:"devices"`
}

// batteryHistory holds the history of the recent devices, keyed by
// Bluetooth address. The engine's lock guards it.
type batteryHistory struct {
	path    string
	devices map[string]*deviceHistory
	dirty   bool
	saved   time.Time
	// seq numbers the snapshots. The file is written outside the engine
	// lock: wmu keeps one write at a time, and written (the snapshot on
	// disk) keeps an older snapshot from replacing a newer one.
	seq     uint64
	wmu     sync.Mutex
	written atomic.Uint64
}

// loadHistory reads history.json from dir; an empty dir keeps the history
// in memory only.
func loadHistory(dir string) *batteryHistory {
	h := &batteryHistory{devices: map[string]*deviceHistory{}}
	if dir == "" {
		return h
	}
	h.path = filepath.Join(dir, "history.json")
	b, err := os.ReadFile(h.path)
	if err != nil {
		return h
	}
	var f historyFile
	if json.Unmarshal(b, &f) != nil {
		return h
	}
	for addr, d := range f.Devices {
		if d == nil || addr == "" {
			continue
		}
		sort.Slice(d.Samples, func(i, j int) bool { return d.Samples[i].T < d.Samples[j].T })
		h.devices[addr] = d
	}
	return h
}

// add records a sample for the device at addr. It reports whether the
// history changed in a way that matters for estimates (a new sample).
func (h *batteryHistory) add(addr string, productID uint16, s histSample) bool {
	d := h.devices[addr]
	if d == nil {
		h.makeRoom()
		d = &deviceHistory{}
		h.devices[addr] = d
	}
	d.ProductID = productID
	if n := len(d.Samples); n > 0 {
		last := &d.Samples[n-1]
		age := time.Duration(s.T-last.T) * time.Second
		switch {
		case age < 0:
			return false // the clock went back
		case s.sameAs(*last):
			if age < historyHeartbeat {
				return false
			}
		case age < historyCoalesce:
			// Keep the time, so that a value that keeps flapping still
			// lets a new sample through every minute.
			s.T = last.T
			*last = s
			h.dirty = true
			return true
		}
	}
	d.Samples = append(d.Samples, s)
	h.dirty = true
	cut, limit := 0, s.T-int64(historyKeep/time.Second)
	for cut < len(d.Samples) && d.Samples[cut].T < limit {
		cut++
	}
	if over := len(d.Samples) - cut - historyMaxLen; over > 0 {
		cut += over
	}
	if cut > 0 {
		d.Samples = append([]histSample(nil), d.Samples[cut:]...)
	}
	return true
}

// makeRoom drops the devices seen longest ago so a new one fits.
func (h *batteryHistory) makeRoom() {
	for len(h.devices) >= historyMaxDevs {
		oldest, at := "", int64(math.MaxInt64)
		for addr, d := range h.devices {
			if t := d.last(); t < at {
				oldest, at = addr, t
			}
		}
		delete(h.devices, oldest)
	}
}

// snapshot returns the JSON to save when a save is due (or forced).
func (h *batteryHistory) snapshot(now time.Time, force bool) ([]byte, uint64) {
	// Forced (at exit), it also covers a snapshot still waiting to be written.
	unsaved := h.dirty || (force && h.written.Load() < h.seq)
	if !unsaved || h.path == "" || (!force && now.Sub(h.saved) < historySaveEvery) {
		return nil, 0
	}
	b, err := json.Marshal(historyFile{Devices: h.devices})
	if err != nil {
		return nil, 0
	}
	h.seq++
	h.dirty, h.saved = false, now
	return b, h.seq
}

// write saves snapshot seq unless a newer one is on disk already.
func (h *batteryHistory) write(b []byte, seq uint64) error {
	h.wmu.Lock()
	defer h.wmu.Unlock()
	if seq <= h.written.Load() {
		return nil
	}
	if err := writeFileAtomic(h.path, b); err != nil {
		return err
	}
	h.written.Store(seq)
	return nil
}

func writeFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HistoryView is the history of one device for the interface.
type HistoryView struct {
	ProductID uint16       `json:"productId"`
	Samples   []histSample `json:"samples"`
	Now       int64        `json:"now"`
	GapSec    int64        `json:"gap"` // samples further apart are separate sessions
}

// TimeLeft estimates, in minutes, how long each part lasts from its current
// level at the pace it ran down while worn over the past week. Zero: no
// estimate (charging, unknown, or too little history).
type TimeLeft struct {
	Left   int `json:"left,omitempty"`
	Right  int `json:"right,omitempty"`
	Single int `json:"single,omitempty"`
}

// Enough history for an estimate: this much time worn, and this much drop.
const (
	estimateMinUse  = 30 * time.Minute
	estimateMinDrop = 10
)

// drainPerHour returns how many percent per hour the part lost while worn.
func drainPerHour(samples []histSample, part int) (float64, bool) {
	var used, drop float64
	gap := int64(historyGap / time.Second)
	for i := 1; i < len(samples); i++ {
		a, b := samples[i-1], samples[i]
		dt := b.T - a.T
		if dt <= 0 || dt > gap || !a.inUse(part) {
			continue
		}
		la, lb := a.level(part), b.level(part)
		if la < 0 || lb < 0 || lb > la || a.charging(part) || b.charging(part) {
			continue
		}
		used += float64(dt)
		drop += float64(la - lb)
	}
	if used < estimateMinUse.Seconds() || drop < estimateMinDrop {
		return 0, false
	}
	return drop / used * 3600, true
}

// estimateTimeLeft returns the time left for the parts in b.
func estimateTimeLeft(samples []histSample, b Battery) *TimeLeft {
	minutes := func(p BatteryPart, part int) int {
		if !p.Available || p.Charging || p.Level <= 0 {
			return 0
		}
		rate, ok := drainPerHour(samples, part)
		if !ok || rate <= 0 {
			return 0
		}
		m := float64(p.Level) / rate * 60
		m = math.Round(m/5) * 5 // no false precision
		return int(math.Max(5, math.Min(m, 99*60)))
	}
	tl := &TimeLeft{Left: minutes(b.Left, partLeft), Right: minutes(b.Right, partRight), Single: minutes(b.Single, partSingle)}
	if *tl == (TimeLeft{}) {
		return nil
	}
	return tl
}

// recordHistoryLocked adds the active device's battery to the history,
// updates its time-left estimate and saves the history now and then. Called
// every second.
func (e *Engine) recordHistoryLocked(now time.Time) bool {
	d := e.dev
	if d == nil || d.Address == "" || (!d.Connected && !d.Nearby) ||
		d.Battery.Source == "" || now.Sub(d.Battery.Updated) > historyFresh {
		return false
	}
	s := sampleFrom(now, d.Battery, d.Ear)
	if s.L < 0 && s.R < 0 && s.C < 0 && s.S < 0 {
		return false
	}
	if e.caps.Demo && e.hist.devices[d.Address] == nil {
		e.hist.devices[d.Address] = demoHistory(now, d.Model.ProductID)
	}
	changed := false
	// Estimates follow every new sample, and are refreshed now and then
	// for a device that just became active.
	if e.hist.add(d.Address, d.Model.ProductID, s) || now.Sub(e.histCalc) >= 30*time.Second {
		e.histCalc = now
		tl := estimateTimeLeft(e.hist.devices[d.Address].Samples, d.Battery)
		if !timeLeftEqual(tl, d.TimeLeft) {
			d.TimeLeft = tl
			changed = true
		}
	}
	e.saveHistoryLocked(now, false)
	return changed
}

func timeLeftEqual(a, b *TimeLeft) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// saveHistoryLocked writes the history when a save is due; force writes it
// now, synchronously (at shutdown).
func (e *Engine) saveHistoryLocked(now time.Time, force bool) {
	h := e.hist
	b, seq := h.snapshot(now, force)
	if b == nil {
		return
	}
	write := func() {
		if err := h.write(b, seq); err != nil {
			e.log.Warn("saving battery history failed", "err", err)
		}
	}
	if force {
		write()
		return
	}
	e.enqueue(write)
}

// History returns the battery history of the active (or last) device.
func (e *Engine) History() HistoryView {
	e.mu.Lock()
	defer e.mu.Unlock()
	v := HistoryView{Samples: []histSample{}, Now: time.Now().Unix(), GapSec: int64(historyGap / time.Second)}
	addr := ""
	if e.dev != nil {
		addr = e.dev.Address
	}
	if addr == "" {
		if ld := e.store.Get().LastDevice; ld != nil {
			addr = ld.Address
		}
	}
	if d := e.hist.devices[addr]; d != nil {
		v.ProductID = d.ProductID
		v.Samples = append(v.Samples, d.Samples...)
	}
	return v
}
