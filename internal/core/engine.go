// Package core is the platform-independent brain of SyncPods: it tracks the
// active AirPods, runs the AAP control session, merges BLE and AAP data and
// implements the iPhone-like features (automatic ear detection, low battery
// alerts, case-open popup, conversation awareness ducking, ...).
package core

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/ble"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// UIHooks connects the engine to the window layer.
type UIHooks interface {
	ShowMain()
	// ShowPopup shows the case-open card; it returns false when the UI cannot
	// show popups (the engine then sends a notification instead).
	ShowPopup(info PopupInfo) bool
	SupportsPopup() bool
	Quit()
}

// UIMessage is an event pushed to UI subscribers (in addition to state).
type UIMessage struct {
	Event string
	Data  []byte
}

// Subscription receives state change signals and UI messages.
type Subscription struct {
	State    <-chan struct{}
	Messages <-chan UIMessage
	state    chan struct{}
	msgs     chan UIMessage
	// passive subscribers (the tray) don't count as an open window.
	passive bool
}

type nearbyEntry struct {
	addr     string
	msg      *ble.Proximity
	rssi     float64
	seen     time.Time
	mine     bool
	resolved bool
}

type aapSession struct {
	addr   string
	cancel context.CancelFunc
	client *aap.Client
}

type pauseState struct {
	paused      bool
	pending     bool
	resumeAfter bool
	token       any
	before      int
	at          time.Time
}

type duckState struct {
	active    bool
	orig, low float64
}

// resumeWindow is how long after an automatic pause we still auto-resume.
const resumeWindow = 10 * time.Minute

// hfpLevel is a battery level a headset reported to the system.
type hfpLevel struct {
	level int
	at    time.Time
}

// hfpAfter: the level the AirPods reported to the system replaces levels
// from broadcasts this much older (the phone stopped seeing them).
const hfpAfter = 5 * time.Minute

// connectedRSSI is the weakest signal still taken from connected AirPods
// when no key identifies them: they are within reach, though some phones
// report weak signals. The user's threshold is meant for other people's
// AirPods.
const connectedRSSI = -88

// Engine is the SyncPods core.
type Engine struct {
	backend platform.Backend
	caps    platform.Caps
	store   *SettingsStore
	log     *slog.Logger
	version string
	sysLang string

	ctx     context.Context
	started time.Time
	actions chan func()

	mu            sync.Mutex
	adapter       AdapterState
	classic       map[string]platform.Device
	nearby        map[string]*nearbyEntry
	modelSeen     map[uint16]time.Time
	lastPopup     map[uint16]time.Time
	dev           *Device
	primaryLeft   *bool
	irk           []byte
	encKey        []byte // decrypts the exact levels in BLE broadcasts
	irkAddr       string // the AirPods irk and encKey belong to
	session       *aapSession
	attS          *attSession
	attMu         sync.Mutex // one ATT read-modify-write at a time
	pause         pauseState
	lowBat        map[string]bool
	popup         *PopupInfo
	scanning      *bool
	scan          *ScanState          // as the backend reports it (Android)
	hfp           map[string]hfpLevel // levels headsets reported to the system
	autostart     bool
	audio         *AudioState
	lastAudioPoll time.Time
	lastHead      time.Time
	headAsked     time.Time // when head tracking was last asked for
	headStopped   time.Time // when it was last stopped
	headLegacy    bool      // the legacy request went out too
	ui            UIHooks
	subs          map[*Subscription]struct{}

	// Announcements, head gestures and audio sharing (announce.go).
	spoken        map[string]spokenEntry
	gest          *gestureSession
	watching      *bool
	share         *ShareState
	lastSharePoll time.Time

	// The driver setup (driver.go). driverHold keeps the control channel
	// closed while the driver is installed or removed.
	driver     *DriverState
	driverHold bool

	// duck is only touched by the action goroutine.
	duck duckState

	// Battery history (history.go).
	hist     *batteryHistory
	histCalc time.Time
}

// NewEngine creates the engine. Call Run to start it.
func NewEngine(backend platform.Backend, store *SettingsStore, log *slog.Logger, version string) *Engine {
	if log == nil {
		log = slog.Default()
	}
	e := &Engine{
		backend:   backend,
		caps:      backend.Caps(),
		store:     store,
		log:       log,
		version:   version,
		sysLang:   backend.SystemLanguage(),
		ctx:       context.Background(),
		actions:   make(chan func(), 512),
		classic:   map[string]platform.Device{},
		nearby:    map[string]*nearbyEntry{},
		modelSeen: map[uint16]time.Time{},
		lastPopup: map[uint16]time.Time{},
		lowBat:    map[string]bool{},
		hfp:       map[string]hfpLevel{},
		subs:      map[*Subscription]struct{}{},
		spoken:    map[string]spokenEntry{},
		hist:      loadHistory(store.Dir()),
	}
	if ld := store.Get().LastDevice; ld != nil && ld.IRK != "" {
		if k, err := hex.DecodeString(ld.IRK); err == nil && len(k) == 16 {
			e.irk, e.irkAddr = k, ld.Address
			if k, err := hex.DecodeString(ld.EncKey); err == nil && len(k) == 16 {
				e.encKey = k
			}
		}
	}
	if on, err := backend.Autostart(); err == nil {
		e.autostart = on
	}
	if ds, ok := backend.(platform.DriverSetup); ok {
		e.driver = &DriverState{DriverStatus: ds.DriverStatus()}
	}
	return e
}

// SetUI attaches the window layer.
func (e *Engine) SetUI(ui UIHooks) {
	e.mu.Lock()
	e.ui = ui
	e.mu.Unlock()
}

// Lang returns the resolved UI language ("en" or "ru").
func (e *Engine) Lang() string {
	return i18n.Resolve(e.store.Get().Language, e.sysLang)
}

// T translates a key into the current language.
func (e *Engine) T(key string, args ...string) string {
	return i18n.T(e.Lang(), key, args...)
}

// Settings returns the current settings.
func (e *Engine) Settings() Settings { return e.store.Get() }

// Run starts the engine and blocks until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) error {
	e.mu.Lock()
	e.ctx = ctx
	e.started = time.Now()
	e.mu.Unlock()

	go e.actionLoop(ctx)

	events := make(chan platform.Event, 512)
	go func() {
		if err := e.backend.Run(ctx, events); err != nil && ctx.Err() == nil {
			e.log.Error("platform backend stopped", "err", err)
			e.mu.Lock()
			e.adapter.Known = true
			e.adapter.Error = err.Error()
			e.mu.Unlock()
			e.changed()
		}
	}()

	e.mu.Lock()
	e.applyScanningLocked()
	e.applyWatchLocked()
	e.mu.Unlock()

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			e.mu.Lock()
			e.stopAAPLocked()
			e.rememberLocked()
			e.saveHistoryLocked(time.Now(), true)
			e.mu.Unlock()
			e.restoreDuck()
			return nil
		case ev := <-events:
			e.handleEvent(ev)
		case <-tick.C:
			e.housekeeping()
		}
	}
}

func (e *Engine) actionLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case f := <-e.actions:
			func() {
				defer func() {
					if r := recover(); r != nil {
						e.log.Error("action panicked", "panic", r, "stack", string(debug.Stack()))
					}
				}()
				f()
			}()
		}
	}
}

// enqueue runs f on the action goroutine (never while holding e.mu).
func (e *Engine) enqueue(f func()) {
	select {
	case e.actions <- f:
	default:
		e.log.Warn("action queue full, dropping action")
	}
}

// ---------------------------------------------------------------------------
// Subscriptions

// Subscribe registers a UI client (a window). Call Unsubscribe when done.
func (e *Engine) Subscribe() *Subscription { return e.subscribe(false) }

// SubscribePassive registers a background observer such as the tray icon.
// Unlike windows, it does not keep head tracking or audio polling running.
func (e *Engine) SubscribePassive() *Subscription { return e.subscribe(true) }

// windowsLocked counts the subscribers that are open windows.
func (e *Engine) windowsLocked() int {
	n := 0
	for s := range e.subs {
		if !s.passive {
			n++
		}
	}
	return n
}

func (e *Engine) subscribe(passive bool) *Subscription {
	s := &Subscription{state: make(chan struct{}, 1), msgs: make(chan UIMessage, 128), passive: passive}
	s.State, s.Messages = s.state, s.msgs
	e.mu.Lock()
	e.subs[s] = struct{}{}
	e.mu.Unlock()
	s.state <- struct{}{}
	return s
}

// Unsubscribe removes a UI client.
func (e *Engine) Unsubscribe(s *Subscription) {
	e.mu.Lock()
	delete(e.subs, s)
	e.mu.Unlock()
}

func (e *Engine) changed() {
	e.mu.Lock()
	for s := range e.subs {
		select {
		case s.state <- struct{}{}:
		default:
		}
	}
	e.mu.Unlock()
}

func (e *Engine) publishLocked(event string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	for s := range e.subs {
		select {
		case s.msgs <- UIMessage{Event: event, Data: b}:
		default:
		}
	}
}

// ---------------------------------------------------------------------------
// State

// State returns a snapshot of the current state.
func (e *Engine) State() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.store.Get()
	s := State{
		Version:        e.version,
		Platform:       e.backend.Name(),
		Caps:           e.caps,
		Adapter:        e.adapter,
		Settings:       st,
		SystemLanguage: e.sysLang,
		Language:       i18n.Resolve(st.Language, e.sysLang),
		Autostart:      e.autostart,
		Nearby:         []Nearby{},
		Classic:        []ClassicDevice{},
		KeyCode:        st.LastDevice.KeyCode(),
	}
	if e.ui != nil {
		s.Popup = e.ui.SupportsPopup()
	}
	if e.dev != nil {
		d := *e.dev
		s.Device = &d
	}
	if e.driver != nil {
		d := *e.driver
		s.Driver = &d
	}
	for _, n := range e.nearby {
		m := models.LookupOrUnknown(n.msg.ProductID)
		nb := Nearby{Address: n.addr, Model: m, RSSI: int(n.rssi), Seen: n.seen, Mine: n.mine,
			Left: partFromPod(n.msg.Left), Right: partFromPod(n.msg.Right), Case: partFromPod(n.msg.Case),
			Single: partFromPod(n.msg.Current)}
		s.Nearby = append(s.Nearby, nb)
	}
	sort.Slice(s.Nearby, func(i, j int) bool { return s.Nearby[i].RSSI > s.Nearby[j].RSSI })
	for addr, c := range e.classic {
		if !c.Apple && !c.Audio && addr != st.PreferredDevice {
			continue
		}
		s.Classic = append(s.Classic, ClassicDevice{Address: addr, Name: c.Name, Connected: c.Connected,
			Paired: c.Paired, Apple: c.Apple, Audio: c.Audio, ProductID: c.ProductID,
			Active: e.dev != nil && e.dev.Address == addr})
	}
	sort.Slice(s.Classic, func(i, j int) bool {
		a, b := s.Classic[i], s.Classic[j]
		if a.Connected != b.Connected {
			return a.Connected
		}
		if a.Apple != b.Apple {
			return a.Apple
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	if e.audio != nil {
		a := *e.audio
		s.Audio = &a
	}
	if e.share != nil && e.caps.AudioShare {
		sh := *e.share
		s.Share = &sh
	}
	s.Gestures = e.gestureStateLocked()
	if e.scan != nil {
		sc := *e.scan
		s.Scan = &sc
	}
	return s
}

// Snapshot returns the state as JSON.
func (e *Engine) Snapshot() []byte {
	b, _ := json.Marshal(e.State())
	return b
}

// Popup returns the last popup information.
func (e *Engine) Popup() *PopupInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.popup == nil {
		return nil
	}
	p := *e.popup
	return &p
}

// ---------------------------------------------------------------------------
// Platform events

func (e *Engine) handleEvent(ev platform.Event) {
	switch ev := ev.(type) {
	case platform.Adapter:
		e.mu.Lock()
		e.adapter = AdapterState{Known: true, Present: ev.Present, Powered: ev.Powered, Name: ev.Name, Error: ev.Error}
		e.mu.Unlock()
		e.changed()
	case platform.Device:
		e.onClassic(ev)
	case platform.Advertisement:
		e.onAdvertisement(ev)
	case platform.HeadsetBattery:
		e.onHeadsetBattery(ev)
	case platform.Scan:
		e.mu.Lock()
		e.scan = &ScanState{State: ev.State, Error: ev.Error, Unfiltered: ev.Unfiltered, LocationOff: ev.LocationOff}
		e.mu.Unlock()
		e.changed()
	case platform.Alert:
		e.onAlert(ev)
	case platform.AlertEnded:
		e.onAlertEnded(ev.Key)
	case platform.CapsChanged:
		caps := e.backend.Caps()
		e.mu.Lock()
		e.caps = caps
		if e.gest != nil && !e.gest.test && (!caps.CallControl || caps.CallSetup != "") {
			e.endGesturesLocked()
		}
		e.applyWatchLocked()
		e.startATTLocked()
		// A driver (Windows) can make the control channel available, or take
		// it away, while the AirPods stay connected.
		if e.dev != nil && e.dev.Connected {
			switch {
			case caps.AAP && e.dev.AAP == AAPUnavailable:
				if d, ok := e.classic[e.dev.Address]; ok {
					e.stopAAPLocked()
					e.startAAPIfPossibleLocked(d)
				}
			case !caps.AAP && e.session != nil:
				e.stopAAPLocked()
				e.dev.AAP, e.dev.AAPError = AAPUnavailable, ""
			}
		}
		e.mu.Unlock()
		e.changed()
		e.refreshDriver()
	}
}

func (e *Engine) isCandidateLocked(d platform.Device, st Settings) bool {
	addr := platform.NormalizeAddress(d.Address)
	return d.Connected && (d.Apple || (st.PreferredDevice != "" && addr == st.PreferredDevice))
}

func (e *Engine) onClassic(d platform.Device) {
	addr := platform.NormalizeAddress(d.Address)
	d.Address = addr
	st := e.store.Get()

	e.mu.Lock()
	if d.Removed {
		delete(e.classic, addr)
	} else {
		e.classic[addr] = d
	}
	if d.Removed || !d.Connected {
		delete(e.hfp, addr)
	}

	switch {
	case e.dev != nil && e.dev.Address == addr:
		if d.Name != "" && (e.dev.Info == nil || e.dev.Info.Name == "") {
			e.dev.Name = d.Name
		}
		// Android reads the Device ID record only after the AirPods
		// connected, so the product ID may come late.
		if d.ProductID != 0 && st.ModelOverride == 0 && e.dev.ModelSource != "did" && e.dev.ModelSource != "number" {
			e.dev.Model, e.dev.ModelSource = models.LookupOrUnknown(d.ProductID), "did"
			e.log.Info("model from the Device ID record", "model", e.dev.Model.Name)
			e.rememberLocked()
		}
		if (!d.Connected || d.Removed) && e.dev.Connected {
			e.log.Info("device disconnected", "address", addr)
			e.onDisconnectLocked()
			e.pickConnectedLocked(st)
		} else if d.Connected && !e.dev.Connected {
			e.log.Info("device reconnected", "address", addr)
			e.dev.Connected = true
			e.dev.LastSeen = time.Now()
			e.startAAPIfPossibleLocked(d)
			e.scheduleConnectNotifyLocked(st)
		}
	case e.isCandidateLocked(d, st):
		preferred := st.PreferredDevice != "" && addr == st.PreferredDevice
		if e.dev == nil || !e.dev.Connected || (preferred && e.dev.Address != st.PreferredDevice) {
			e.selectDeviceLocked(d, st)
		}
	}
	e.applyHeadsetBatteryLocked(time.Now())
	e.applyScanningLocked()
	e.mu.Unlock()
	e.changed()
}

// pickConnectedLocked switches to another connected candidate, if any.
func (e *Engine) pickConnectedLocked(st Settings) {
	var best *platform.Device
	for _, c := range e.classic {
		c := c
		if !e.isCandidateLocked(c, st) || (e.dev != nil && c.Address == e.dev.Address) {
			continue
		}
		if best == nil || c.Address == st.PreferredDevice {
			best = &c
		}
	}
	if best != nil {
		e.selectDeviceLocked(*best, st)
	}
}

// modelReported is true for a model the AirPods reported themselves, as
// opposed to a guess from the name (or the user's choice).
func modelReported(source string) bool {
	return source == "did" || source == "ble" || source == "number" || source == "remembered"
}

// modelGuessed is true while the model is only a guess, which a product ID
// from the AirPods may replace.
func modelGuessed(source string) bool {
	return source == "name" || source == "unknown" || source == "remembered"
}

func (e *Engine) resolveModelLocked(productID uint16, name string, st Settings) (models.Model, string) {
	if st.ModelOverride != 0 {
		return models.LookupOrUnknown(uint16(st.ModelOverride)), "override"
	}
	if productID != 0 {
		return models.LookupOrUnknown(productID), "did"
	}
	if m, ok := models.GuessFromName(name); ok {
		return m, "name"
	}
	return models.Unknown(0), "unknown"
}

// modelForLocked picks a device's model: the user's choice, the product ID
// from the system, the model the AirPods reported last time (Windows gives
// no product ID), or a guess from the name.
func (e *Engine) modelForLocked(productID uint16, name, address string, st Settings) (models.Model, string) {
	model, source := e.resolveModelLocked(productID, name, st)
	if source == "name" || source == "unknown" {
		if ld := st.LastDevice; ld != nil && ld.Address == address && modelReported(ld.ModelSource) {
			if m, ok := models.Lookup(ld.ProductID); ok {
				return m, "remembered"
			}
		}
	}
	return model, source
}

// refineModelByNumberLocked identifies the model from the model number the
// AirPods report when the product ID gave nothing better: a guess from the
// name, or an ID SyncPods doesn't know.
func (e *Engine) refineModelByNumberLocked(st Settings) {
	d := e.dev
	if d == nil || d.Info == nil || st.ModelOverride != 0 {
		return
	}
	if d.Model.Known && !modelGuessed(d.ModelSource) {
		return
	}
	if m, ok := models.LookupNumber(d.Info.ModelNumber); ok {
		d.Model, d.ModelSource = m, "number"
	}
}

func (e *Engine) selectDeviceLocked(d platform.Device, st Settings) {
	if e.dev != nil && e.dev.Connected && e.dev.Address != d.Address {
		e.onDisconnectLocked()
	}
	model, source := e.modelForLocked(d.ProductID, d.Name, d.Address, st)
	name := d.Name
	if name == "" {
		name = model.Name
	}
	prev := e.dev
	e.dev = &Device{
		Address:     d.Address,
		Name:        name,
		Connected:   d.Connected,
		AAP:         AAPUnavailable,
		Model:       model,
		ModelSource: source,
		Battery:     unknownBattery(),
		Ear:         unknownEar(),
		LastSeen:    time.Now(),
	}
	// Keep BLE data gathered while the device was only "nearby".
	if prev != nil && prev.Address == "" && (prev.Model.ProductID == model.ProductID || source == "name" || source == "unknown") {
		e.dev.Battery = prev.Battery
		e.dev.Ear = prev.Ear
		e.dev.Nearby = prev.Nearby
		e.dev.RSSI = prev.RSSI
		e.dev.Color = prev.Color
		if source == "name" || source == "unknown" {
			e.dev.Model, e.dev.ModelSource = prev.Model, "ble"
		}
	}
	if e.irkAddr != "" && e.irkAddr != d.Address {
		e.irk, e.encKey, e.irkAddr = nil, nil, ""
	}
	e.pause = pauseState{}
	e.lowBat = map[string]bool{}
	e.log.Info("active device", "address", d.Address, "name", name, "model", e.dev.Model.Name, "source", e.dev.ModelSource)
	if d.Connected {
		e.startAAPIfPossibleLocked(d)
		e.scheduleConnectNotifyLocked(st)
	}
	e.rememberLocked()
}

func (e *Engine) onDisconnectLocked() {
	d := e.dev
	if d == nil {
		return
	}
	d.Connected = false
	d.AAP = AAPUnavailable
	d.AAPError = ""
	d.HeadTracking = false
	d.Speaking = false
	d.LastSeen = time.Now()
	e.gest = nil
	if sh, ok := e.backend.(platform.AudioSharer); ok && e.share != nil && len(e.share.Active) > 0 {
		e.enqueue(func() {
			if err := sh.StopSharing(); err != nil {
				e.log.Warn("stopping audio sharing failed", "err", err)
			}
			e.pollShare()
		})
	}
	e.stopAAPLocked()
	e.pause = pauseState{}
	e.lowBat = map[string]bool{}
	e.enqueue(e.restoreDuck)
	e.rememberLocked()
}

func (e *Engine) scheduleConnectNotifyLocked(st Settings) {
	if !st.ConnectNotify {
		return
	}
	time.AfterFunc(3*time.Second, func() {
		e.mu.Lock()
		d := e.dev
		if d == nil || !d.Connected {
			e.mu.Unlock()
			return
		}
		lang := i18n.Resolve(e.store.Get().Language, e.sysLang)
		title := i18n.T(lang, "notify.connected", "name", d.Name)
		body := batterySummary(lang, d.Battery, d.Model)
		e.mu.Unlock()
		e.notify("connected", title, body)
	})
}

// rememberLocked stores the active device as the "last seen" device.
func (e *Engine) rememberLocked() {
	d := e.dev
	if d == nil || d.Address == "" {
		return
	}
	ld := &LastDevice{Address: d.Address, Name: d.Name, ProductID: d.Model.ProductID, ModelSource: d.ModelSource, Seen: time.Now()}
	// Keep a model the AirPods reported over a guess from the name.
	if old := e.store.Get().LastDevice; old != nil && old.Address == d.Address &&
		modelReported(old.ModelSource) && !modelReported(d.ModelSource) {
		ld.ProductID, ld.ModelSource = old.ProductID, old.ModelSource
	}
	if d.Battery.Source != "" {
		b := d.Battery
		ld.Battery = &b
	}
	if len(e.irk) == 16 && e.irkAddr == d.Address {
		ld.IRK = hex.EncodeToString(e.irk)
		if len(e.encKey) == 16 {
			ld.EncKey = hex.EncodeToString(e.encKey)
		}
	}
	e.enqueue(func() {
		if err := e.store.Update(func(s *Settings) { s.LastDevice = ld }); err != nil {
			e.log.Warn("saving last device failed", "err", err)
		}
	})
}

// ---------------------------------------------------------------------------
// AAP session

func (e *Engine) startAAPIfPossibleLocked(d platform.Device) {
	if !e.caps.AAP || e.dev == nil || e.driverHold {
		return
	}
	if !d.AAP && !d.Apple {
		return
	}
	if e.session != nil && e.session.addr == d.Address {
		return
	}
	e.stopAAPLocked()
	ctx, cancel := context.WithCancel(e.ctx)
	s := &aapSession{addr: d.Address, cancel: cancel}
	e.session = s
	e.dev.AAP = AAPConnecting
	e.dev.AAPError = ""
	go e.runAAP(ctx, s)
}

func (e *Engine) stopAAPLocked() {
	if e.session != nil {
		e.session.cancel()
		e.session = nil
	}
	e.stopATTLocked()
}

func (e *Engine) runAAP(ctx context.Context, s *aapSession) {
	backoff := time.Second
	failures := 0
	for ctx.Err() == nil {
		t, err := e.backend.OpenAAP(ctx, s.addr)
		if err != nil {
			failures++
			e.log.Warn("AAP connect failed", "address", s.addr, "attempt", failures, "err", err)
			unsupported := errors.Is(err, platform.ErrNotSupported)
			e.mu.Lock()
			if e.session == s && e.dev != nil {
				if unsupported {
					e.dev.AAP = AAPUnavailable
				} else if failures >= 2 {
					e.dev.AAP = AAPError
				}
				e.dev.AAPError = err.Error()
			}
			e.mu.Unlock()
			e.changed()
			if unsupported {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}

		client := aap.NewClient(t, e.log)
		e.mu.Lock()
		if e.session != s {
			e.mu.Unlock()
			_ = client.Close()
			return
		}
		s.client = client
		flags := byte(e.store.Get().FeatureFlags)
		e.mu.Unlock()
		e.log.Info("AAP channel open", "address", s.addr)
		backoff, failures = time.Second, 0

		err = client.Run(ctx, flags, func(ev aap.Event) { e.onAAP(s, ev) })
		e.log.Info("AAP channel closed", "address", s.addr, "err", err)

		e.mu.Lock()
		if e.session == s {
			s.client = nil
			e.gest = nil
			if e.dev != nil {
				e.dev.HeadTracking = false
				if e.dev.Connected {
					e.dev.AAP = AAPConnecting
				}
			}
			e.applyScanningLocked()
		}
		e.mu.Unlock()
		e.changed()
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (e *Engine) onAAP(s *aapSession, ev aap.Event) {
	e.mu.Lock()
	if e.session != s || e.dev == nil {
		e.mu.Unlock()
		return
	}
	d := e.dev
	changed := true
	switch ev := ev.(type) {
	case aap.ReadyEvent:
		d.AAP = AAPConnected
		d.AAPError = ""
		e.applyScanningLocked()
		e.startATTLocked()
	case aap.BatteryEvent:
		b := unknownBattery()
		for _, en := range ev.Entries {
			part := BatteryPart{Level: en.Level, Charging: en.Status.Charging(), Available: en.Available(), Optimized: en.Status == aap.BatteryOptimized}
			switch en.Component {
			case aap.ComponentLeft:
				b.Left = part
			case aap.ComponentRight:
				b.Right = part
			case aap.ComponentCase:
				b.Case = part
			case aap.ComponentSingle:
				b.Single = part
			}
		}
		b.Case = lastKnown(d.Battery.Case, d.Battery.Updated, b.Case)
		b.Source, b.Updated = "aap", time.Now()
		d.Battery = b
		d.AAP = AAPConnected
		e.checkLowBatteryLocked()
	case aap.EarEvent:
		d.AAP = AAPConnected
		e.updateEarLocked(earFromAAP(ev.Primary, ev.Secondary, e.primaryLeft))
	case aap.ControlEvent:
		applyControl(&d.Controls, ev.Value)
	case aap.EQEvent:
		eq := ev.EQ
		d.Controls.EQ = &eq
	case aap.InfoEvent:
		info := ev.Info
		d.Info = &info
		if info.Name != "" {
			d.Name = info.Name
		}
		e.refineModelByNumberLocked(e.store.Get())
	case aap.ConversationEvent:
		d.Speaking = ev.Level == 1 || ev.Level == 2
		if e.store.Get().CADucking && e.backend.Volume() != nil {
			lvl := ev.Level
			e.enqueue(func() { e.duckApply(lvl) })
		}
	case aap.HeadTrackingEvent:
		now := time.Now()
		if !d.HeadTracking && now.Sub(e.headStopped) < headStopGrace {
			changed = false // sent before the AirPods got the stop
			break
		}
		changed = !d.HeadTracking
		d.HeadTracking = true
		if now.Sub(e.lastHead) >= 30*time.Millisecond {
			e.lastHead = now
			e.publishLocked("head", ev.Sample)
		}
		e.onHeadSampleLocked(ev.Sample, now)
	case aap.KeysEvent:
		if len(ev.Keys.IRK) == 16 {
			e.irk, e.encKey, e.irkAddr = ev.Keys.IRK, nil, d.Address
			if len(ev.Keys.EncKey) == 16 {
				e.encKey = ev.Keys.EncKey
			}
			e.log.Info("received proximity keys; BLE advertisements can now be matched exactly", "exactBattery", e.encKey != nil)
			e.rememberLocked()
		}
		changed = false
	case aap.StemEvent:
		e.log.Info("stem press", "type", ev.Press.Type, "bud", ev.Press.Bud)
		changed = false
	case aap.UnknownEvent:
		changed = false
	}
	e.mu.Unlock()
	if changed {
		e.changed()
	}
}

func earFromAAP(primary, secondary aap.EarState, primaryLeft *bool) Ear {
	ear := Ear{Known: true, Source: "aap"}
	for _, s := range []aap.EarState{primary, secondary} {
		if s == aap.InEar {
			ear.Count++
		}
	}
	p, s := primary.String(), secondary.String()
	if primaryLeft != nil {
		ear.Sided = true
		if *primaryLeft {
			ear.Left, ear.Right = p, s
		} else {
			ear.Left, ear.Right = s, p
		}
	} else {
		ear.Left, ear.Right = p, s
	}
	return ear
}

func applyControl(c *Controls, v aap.ControlValue) {
	switch v.ID {
	case aap.CtlListeningMode:
		if m := aap.ListeningMode(v.Data[0]).String(); m != "" {
			c.ListeningMode = m
		}
	case aap.CtlListeningModeCycle:
		var modes []string
		for _, m := range aap.ModesFromMask(v.Data[0]) {
			modes = append(modes, m.String())
		}
		c.ListeningCycle = modes
	case aap.CtlConversationAwareness:
		c.ConversationAwareness = ptr(v.Bool())
	case aap.CtlPersonalizedVolume:
		c.PersonalizedVolume = ptr(v.Bool())
	case aap.CtlOneBudANC:
		c.OneBudANC = ptr(v.Bool())
	case aap.CtlVolumeSwipe:
		c.VolumeSwipe = ptr(v.Bool())
	case aap.CtlEarDetection:
		c.EarDetection = ptr(v.Bool())
	case aap.CtlAllowOffOption:
		c.AllowOff = ptr(v.Bool())
	case aap.CtlAdaptiveStrength:
		c.AdaptiveStrength = ptr(int(v.Data[0]))
	case aap.CtlPressSpeed:
		c.PressSpeed = ptr(int(v.Data[0]))
	case aap.CtlPressHoldDuration:
		c.HoldDuration = ptr(int(v.Data[0]))
	case aap.CtlMicMode:
		c.MicMode = ptr(int(v.Data[0]))
	case aap.CtlChimeVolume:
		c.ToneVolume = ptr(int(v.Data[0]))
	case aap.CtlVolumeSwipeInterval:
		c.SwipeDuration = ptr(int(v.Data[0]))
	case aap.CtlInCaseTone:
		c.CaseSounds = ptr(v.Bool())
	case aap.CtlCallManagement:
		if hangUp, ok := v.HangUpOnce(); ok {
			c.HangUpOnce = ptr(hangUp)
		}
	case aap.CtlSleepDetection:
		c.SleepDetection = ptr(v.Bool())
	case aap.CtlDynamicEndOfCharge:
		c.ChargeLimit = ptr(v.Bool())
	case aap.CtlHearingAid:
		c.HearingAid = ptr(v.Data[1] == aap.On)
	case aap.CtlHearingAssist:
		c.HearingAssist = ptr(v.Bool())
	case aap.CtlAmplificationSwipe:
		c.AmplificationSwipe = ptr(v.Bool())
	}
}

// ---------------------------------------------------------------------------
// BLE advertisements

func (e *Engine) onAdvertisement(ad platform.Advertisement) {
	msg, err := ble.ParseManufacturerData(ad.Data)
	if err != nil {
		return
	}
	addr := platform.NormalizeAddress(ad.Address)
	now := ad.At
	if now.IsZero() {
		now = time.Now()
	}
	st := e.store.Get()

	e.mu.Lock()
	n, ok := e.nearby[addr]
	if !ok {
		n = &nearbyEntry{addr: addr, rssi: float64(ad.RSSI)}
		e.nearby[addr] = n
	} else {
		n.rssi = 0.6*n.rssi + 0.4*float64(ad.RSSI)
	}
	n.msg, n.seen = msg, now

	prevModelSeen := e.modelSeen[msg.ProductID]
	if n.rssi >= float64(st.RSSIThreshold) {
		e.modelSeen[msg.ProductID] = now
	}

	// Is this advertisement from our AirPods? The IRK decides when it
	// belongs to them (keys imported for other AirPods don't count).
	n.mine, n.resolved = false, false
	keys := len(e.irk) == 16 && (e.dev == nil || e.dev.Address == "" || e.dev.Address == e.irkAddr)
	if a, err := ble.ParseAddress(addr); err == nil && keys && a.IsResolvable() {
		n.resolved = ble.ResolveRPA(e.irk, a)
		n.mine = n.resolved
	}
	minRSSI := float64(st.RSSIThreshold)
	if e.dev != nil && e.dev.Connected {
		minRSSI = min(minRSSI, connectedRSSI)
	}
	if !n.resolved && !keys && n.rssi >= minRSSI {
		if e.dev == nil {
			n.mine = true
		} else {
			// While the model is only a guess, any AirPods model may be
			// ours: then they must be the strongest of all.
			src := e.dev.ModelSource
			guessed := src == "name" || src == "unknown"
			same := msg.ProductID == e.dev.Model.ProductID || guessed
			n.mine = same && e.strongestLocked(n, now, guessed)
		}
	}

	if n.mine {
		if e.dev == nil {
			model := models.LookupOrUnknown(msg.ProductID)
			if st.ModelOverride != 0 {
				model = models.LookupOrUnknown(uint16(st.ModelOverride))
			}
			e.dev = &Device{Name: model.Name, Model: model, ModelSource: "ble", AAP: AAPUnavailable,
				Battery: unknownBattery(), Ear: unknownEar()}
			if ld := st.LastDevice; ld != nil && ld.ProductID == msg.ProductID && ld.Name != "" {
				e.dev.Name = ld.Name
			}
		}
		e.applyBLELocked(msg, n, now, st)
	}

	// The case was opened (AirPods appeared after being silent).
	appeared := prevModelSeen.IsZero() || now.Sub(prevModelSeen) > 20*time.Second
	strong := n.rssi >= float64(max(st.RSSIThreshold, -62))
	connected := e.dev != nil && e.dev.Connected
	if st.Popup && appeared && strong && (n.mine || !connected) && time.Since(e.started) > 8*time.Second &&
		time.Since(e.lastPopup[msg.ProductID]) > 45*time.Second {
		e.lastPopup[msg.ProductID] = time.Now()
		e.triggerPopupLocked(n, msg)
	}
	e.mu.Unlock()
	e.changed()
}

// strongestLocked reports whether n is the strongest recent advertiser of its
// model, or of all models with anyModel (other people's AirPods nearby
// should not be mistaken for ours).
func (e *Engine) strongestLocked(n *nearbyEntry, now time.Time, anyModel bool) bool {
	for _, o := range e.nearby {
		if o != n && (anyModel || o.msg.ProductID == n.msg.ProductID) && now.Sub(o.seen) < 5*time.Second && o.rssi > n.rssi+6 {
			return false
		}
	}
	return true
}

func (e *Engine) applyBLELocked(msg *ble.Proximity, n *nearbyEntry, now time.Time, st Settings) {
	d := e.dev
	d.Nearby = true
	d.Resolved = n.resolved
	d.RSSI = int(n.rssi)
	d.LastSeen = now
	pl := msg.PrimaryLeft
	e.primaryLeft = &pl

	if st.ModelOverride == 0 && msg.ProductID != 0 && msg.ProductID != d.Model.ProductID && modelGuessed(d.ModelSource) {
		d.Model, d.ModelSource = models.LookupOrUnknown(msg.ProductID), "ble"
		e.rememberLocked()
	}
	if msg.HasColor {
		d.Color = models.ColorName(msg.Color)
	}
	if msg.HasLid && (msg.ThisInCase || msg.BothInCase) {
		d.LidOpen = ptr(msg.LidOpen)
	} else {
		d.LidOpen = nil
	}

	aapFresh := d.AAP == AAPConnected && d.Battery.Source == "aap" && now.Sub(d.Battery.Updated) < 3*time.Minute
	if !aapFresh {
		b := d.Battery
		if d.Model.Caps.SingleBattery {
			b.Single = partFromPod(msg.Current)
			b.Left, b.Right, b.Case = BatteryPart{Level: -1}, BatteryPart{Level: -1}, BatteryPart{Level: -1}
		} else {
			b.Left, b.Right, b.Case = partFromPod(msg.Left), partFromPod(msg.Right), partFromPod(msg.Case)
			b.Single = BatteryPart{Level: -1} // the one level from the system, if any
		}
		b.Source, b.Updated = "ble", now
		// The AirPods' own key reveals 1% levels in the broadcast; only for
		// broadcasts the IRK proved to be theirs.
		if n.resolved && len(e.encKey) == 16 && !d.Model.Caps.SingleBattery {
			if x, ok := msg.Decrypt(e.encKey); ok {
				exact := func(p ble.Pod, coarse BatteryPart) BatteryPart {
					if p.Known() {
						return partFromPod(p)
					}
					return coarse
				}
				b.Left, b.Right, b.Case = exact(x.Left, b.Left), exact(x.Right, b.Right), exact(x.Case, b.Case)
				b.Source = "ble-exact"
			}
		}
		if !d.Model.Caps.SingleBattery {
			b.Case = lastKnown(d.Battery.Case, d.Battery.Updated, b.Case)
		}
		d.Battery = b
		e.checkLowBatteryLocked()
	}

	if d.AAP != AAPConnected && d.Model.Caps.EarDetection {
		pos := func(p ble.Pod, isCurrent bool) string {
			switch {
			case p.InEar:
				return EarIn
			case msg.BothInCase || (isCurrent && msg.ThisInCase):
				return EarCase
			}
			return EarOut
		}
		leftCur := msg.PrimaryLeft
		e.updateEarLocked(Ear{Known: true, Sided: true, Source: "ble", Count: msg.InEarCount(),
			Left: pos(msg.Left, leftCur), Right: pos(msg.Right, !leftCur)})
	}
}

// onHeadsetBattery stores a level a headset reported to the system.
func (e *Engine) onHeadsetBattery(ev platform.HeadsetBattery) {
	addr := platform.NormalizeAddress(ev.Address)
	now := time.Now()
	e.mu.Lock()
	if ev.Level < 0 || ev.Level > 100 {
		delete(e.hfp, addr)
	} else {
		e.hfp[addr] = hfpLevel{level: ev.Level, at: now}
	}
	changed := e.applyHeadsetBatteryLocked(now)
	e.mu.Unlock()
	if changed {
		e.changed()
	}
}

// applyHeadsetBatteryLocked shows the one level the AirPods reported to the
// system while nothing better is known: no control channel and no recent
// broadcast (some phones never see the broadcasts).
func (e *Engine) applyHeadsetBatteryLocked(now time.Time) bool {
	d := e.dev
	if d == nil || !d.Connected {
		return false
	}
	lv, ok := e.hfp[d.Address]
	if !ok {
		return false
	}
	switch d.Battery.Source {
	case "aap", "ble", "ble-exact":
		if d.AAP == AAPConnected || now.Sub(d.Battery.Updated) < hfpAfter {
			return false
		}
	case "hfp":
		if d.Battery.Single.Level == lv.level {
			return false
		}
	}
	b := unknownBattery()
	b.Single = BatteryPart{Level: lv.level, Available: true}
	b.Source, b.Updated = "hfp", lv.at
	d.Battery = b
	e.checkLowBatteryLocked()
	return true
}

func (e *Engine) triggerPopupLocked(n *nearbyEntry, msg *ble.Proximity) {
	model := models.LookupOrUnknown(msg.ProductID)
	name := model.Name
	connected := false
	if n.mine && e.dev != nil {
		name = e.dev.Name
		connected = e.dev.Connected
	}
	info := PopupInfo{Name: name, Model: model, Left: partFromPod(msg.Left), Right: partFromPod(msg.Right),
		Case: partFromPod(msg.Case), Single: partFromPod(msg.Current), Connected: connected, Mine: n.mine, At: time.Now()}
	if model.Caps.SingleBattery {
		info.Left, info.Right, info.Case = BatteryPart{Level: -1}, BatteryPart{Level: -1}, BatteryPart{Level: -1}
	} else {
		info.Single = BatteryPart{Level: -1}
	}
	e.showPopupLocked(info)
}

func (e *Engine) showPopupLocked(info PopupInfo) {
	e.popup = &info
	ui := e.ui
	e.log.Info("popup", "name", info.Name, "battery", e.popupSummary(info))
	e.enqueue(func() {
		if ui != nil && ui.ShowPopup(info) {
			return
		}
		e.NotifyPopup(info)
	})
}

func (e *Engine) popupSummary(info PopupInfo) string {
	lang := i18n.Resolve(e.store.Get().Language, e.sysLang)
	b := Battery{Left: info.Left, Right: info.Right, Case: info.Case, Single: info.Single}
	return batterySummary(lang, b, info.Model)
}

// NotifyPopup shows the case-open information as a notification. UIs call
// it when their pop-up window could not be opened. Must not be called with
// the engine lock held.
func (e *Engine) NotifyPopup(info PopupInfo) {
	e.notify("popup", info.Name, e.popupSummary(info))
}

// ---------------------------------------------------------------------------
// Features: ear detection, low battery, conversation awareness

func (e *Engine) updateEarLocked(ear Ear) {
	d := e.dev
	old := d.Ear
	d.Ear = ear
	prev := -1
	if old.Known {
		prev = old.Count
	}
	e.onEarCountLocked(prev, ear.Count)
}

// onEarCountLocked implements automatic ear detection: pause when an AirPod
// is removed, resume when it is put back (like an iPhone).
func (e *Engine) onEarCountLocked(prev, cur int) {
	if prev < 0 || prev == cur || e.dev == nil || !e.dev.Connected {
		return
	}
	media := e.backend.Media()
	if media == nil {
		return
	}
	st := e.store.Get()
	if cur < prev {
		if !st.AutoPause || (cur > 0 && !st.PauseOnOne) || e.pause.paused || e.pause.pending {
			return
		}
		e.pause.pending = true
		e.pause.resumeAfter = false
		before := prev
		e.log.Info("AirPod removed, pausing media", "inEar", cur)
		e.enqueue(func() {
			paused, token, err := media.PauseIfPlaying()
			e.mu.Lock()
			e.pause.pending = false
			if err != nil {
				e.mu.Unlock()
				e.log.Warn("pause failed", "err", err)
				return
			}
			if !paused {
				e.mu.Unlock()
				return
			}
			if e.pause.resumeAfter && st.AutoResume {
				e.pause.resumeAfter = false
				e.mu.Unlock()
				_ = media.Resume(token)
				return
			}
			e.pause.paused, e.pause.token, e.pause.before, e.pause.at = true, token, before, time.Now()
			e.mu.Unlock()
		})
		return
	}
	if e.pause.pending {
		e.pause.resumeAfter = true
		return
	}
	if e.pause.paused && cur >= e.pause.before {
		token := e.pause.token
		e.pause.paused = false
		if st.AutoResume && time.Since(e.pause.at) < resumeWindow {
			e.log.Info("AirPods back in ear, resuming media")
			e.enqueue(func() {
				if err := media.Resume(token); err != nil {
					e.log.Warn("resume failed", "err", err)
				}
			})
		}
	}
}

func (e *Engine) checkLowBatteryLocked() {
	d := e.dev
	st := e.store.Get()
	if d == nil || !d.Connected || !st.LowBattery {
		return
	}
	lang := i18n.Resolve(st.Language, e.sysLang)
	parts := []struct {
		key  string
		part BatteryPart
	}{{"left", d.Battery.Left}, {"right", d.Battery.Right}, {"case", d.Battery.Case}, {"single", d.Battery.Single}}
	var low []string
	for _, p := range parts {
		if !p.part.Available {
			continue
		}
		if p.part.Charging || p.part.Level > st.LowBatteryLevel+5 {
			delete(e.lowBat, p.key)
			continue
		}
		if p.part.Level <= st.LowBatteryLevel && !e.lowBat[p.key] {
			e.lowBat[p.key] = true
			low = append(low, fmt.Sprintf("%s %d%%", i18n.T(lang, "part."+p.key), p.part.Level))
		}
	}
	if len(low) > 0 {
		title := i18n.T(lang, "notify.lowBattery")
		body := i18n.T(lang, "notify.lowBatteryBody", "name", d.Name, "parts", strings.Join(low, ", "))
		go e.notify("battery", title, body)
	}
}

// duckApply lowers the volume while the user is speaking (conversation
// awareness) and gradually restores it. Runs on the action goroutine.
func (e *Engine) duckApply(level byte) {
	vol := e.backend.Volume()
	if vol == nil {
		return
	}
	st := e.store.Get()
	switch {
	case level == 1 || level == 2:
		if !e.duck.active {
			cur, err := vol.Volume()
			if err != nil {
				e.log.Warn("reading volume failed", "err", err)
				return
			}
			e.duck = duckState{active: true, orig: cur, low: cur * float64(st.CADuckLevel) / 100}
		}
		_ = vol.SetVolume(e.duck.low)
	case e.duck.active && level >= 8:
		_ = vol.SetVolume(e.duck.orig)
		e.duck.active = false
	case e.duck.active && level >= 3:
		frac := float64(level-2) / 6
		_ = vol.SetVolume(e.duck.low + (e.duck.orig-e.duck.low)*frac)
	}
}

// restoreDuck restores the volume if it is lowered (action goroutine).
func (e *Engine) restoreDuck() {
	if !e.duck.active {
		return
	}
	if vol := e.backend.Volume(); vol != nil {
		_ = vol.SetVolume(e.duck.orig)
	}
	e.duck.active = false
}

// notify shows an in-app toast and a system notification.
func (e *Engine) notify(tag, title, body string) {
	e.mu.Lock()
	e.publishLocked("toast", map[string]string{"title": title, "body": body})
	system := e.caps.Notifications
	e.mu.Unlock()
	if !system {
		return
	}
	e.enqueue(func() {
		if err := e.backend.Notify(platform.Notification{Tag: tag, Title: title, Body: body}); err != nil {
			e.log.Warn("notification failed", "err", err)
		}
	})
}

// batterySummary formats "L 80% · R 75% · Case 60%".
func batterySummary(lang string, b Battery, m models.Model) string {
	var parts []string
	add := func(key string, p BatteryPart) {
		if !p.Available {
			return
		}
		s := fmt.Sprintf("%s %d%%", i18n.T(lang, "short."+key), p.Level)
		if p.Charging {
			s += " ⚡"
		}
		parts = append(parts, s)
	}
	if m.Caps.SingleBattery || b.Single.Available {
		add("single", b.Single)
	}
	add("left", b.Left)
	add("right", b.Right)
	add("case", b.Case)
	if len(parts) == 0 {
		return i18n.T(lang, "battery.unknown")
	}
	return strings.Join(parts, " · ")
}

// BatteryLine formats a battery on one line, as the tray does:
// "L 92% · R 87% · Case 64% ⚡".
func BatteryLine(lang string, b Battery, m models.Model) string {
	return batterySummary(lang, b, m)
}

// BatterySummary formats the active device's battery for the tray.
func (e *Engine) BatterySummary() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dev == nil {
		return ""
	}
	return batterySummary(i18n.Resolve(e.store.Get().Language, e.sysLang), e.dev.Battery, e.dev.Model)
}

// ---------------------------------------------------------------------------
// Housekeeping

func (e *Engine) mineSeenWithinLocked(d time.Duration) bool {
	for _, n := range e.nearby {
		if n.mine && time.Since(n.seen) < d {
			return true
		}
	}
	return false
}

func (e *Engine) applyScanningLocked() {
	st := e.store.Get()
	want := st.BLEScan && e.caps.BLE && !(e.dev != nil && e.dev.AAP == AAPConnected)
	if e.scanning != nil && *e.scanning == want {
		return
	}
	e.scanning = ptr(want)
	backend := e.backend
	e.enqueue(func() { backend.SetScanning(want) })
}

func (e *Engine) housekeeping() {
	now := time.Now()
	changed := false
	e.mu.Lock()
	for addr, n := range e.nearby {
		if now.Sub(n.seen) > 60*time.Second {
			delete(e.nearby, addr)
			changed = true
		}
	}
	if d := e.dev; d != nil {
		if d.Nearby && !e.mineSeenWithinLocked(15*time.Second) {
			d.Nearby = false
			changed = true
		}
		if d.Address == "" && !d.Nearby {
			e.dev = nil
			changed = true
		}
	}
	if e.housekeepAnnounceLocked(now) {
		changed = true
	}
	if e.applyHeadsetBatteryLocked(now) {
		changed = true
	}
	if e.recordHistoryLocked(now) {
		changed = true
	}
	// Stop head tracking when no window is open any more (unless SyncPods
	// is listening for head gestures).
	if d := e.dev; d != nil && d.HeadTracking && e.windowsLocked() == 0 && e.gest == nil {
		if e.session != nil && e.session.client != nil {
			d.HeadTracking = false
			e.stopHeadLocked(e.session.client)
			changed = true
		}
	}
	pollAudio := e.windowsLocked() > 0 && e.backend.Volume() != nil && now.Sub(e.lastAudioPoll) > 4*time.Second
	if pollAudio {
		e.lastAudioPoll = now
	}
	pollShare := e.windowsLocked() > 0 && e.caps.AudioShare && now.Sub(e.lastSharePoll) > 4*time.Second
	if pollShare {
		e.lastSharePoll = now
	}
	e.applyScanningLocked()
	e.mu.Unlock()
	if pollAudio {
		e.enqueue(e.pollAudio)
	}
	if pollShare {
		e.enqueue(e.pollShare)
	}
	if changed {
		e.changed()
	}
}

func (e *Engine) pollAudio() {
	vol := e.backend.Volume()
	if vol == nil {
		return
	}
	v, err := vol.Volume()
	if err != nil {
		return
	}
	b, _ := vol.Balance()
	e.mu.Lock()
	changed := e.audio == nil || e.audio.Volume != v || e.audio.Balance != b
	e.audio = &AudioState{Volume: v, Balance: b}
	e.mu.Unlock()
	if changed {
		e.changed()
	}
}
