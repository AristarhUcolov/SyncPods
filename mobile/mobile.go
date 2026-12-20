// Package mobile is the Go side of the Android app, bound with gomobile:
//
//	gomobile bind -target=android/arm64,android/amd64 -androidapi 26 \
//	    -javapkg=app.syncpods.core -o android/app/libs/syncpods.aar ./mobile
//
// The Kotlin side implements Host (Bluetooth, audio, notifications) and
// reports Bluetooth events with the On* functions. The Go side runs the same
// engine, local server and web UI as the desktop apps; the app shows the UI
// in a WebView that loads PageURL.
package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/server"
	"github.com/AristarhUcolov/SyncPods/internal/ui"
)

// version is set at build time with -ldflags "-X ...mobile.version=...".
var version = "1.3.0"

// Host is implemented by the Android app. Its methods are called from Go
// goroutines, never from the Android main thread.
type Host interface {
	// OpenAAP connects the AirPods control channel (L2CAP PSM 0x1001) and
	// blocks until it is open. Throw an exception whose message contains
	// "unsupported" when the phone cannot open such channels at all.
	OpenAAP(address string) (Socket, error)
	// SetScanning starts or stops the BLE scan for Apple advertisements.
	SetScanning(on bool)
	// IsPlaying reports whether music is playing.
	IsPlaying() bool
	// MediaCommand sends "play", "pause", "playpause", "next" or "previous".
	MediaCommand(cmd string) error
	// Volume returns the media volume (0..1), or a negative value if unknown.
	Volume() float64
	SetVolume(v float64) error
	// ShowNotification shows a notification; one with the same tag replaces it.
	ShowNotification(tag, title, body string)
	// OpenURL opens "settings:bluetooth", "settings:sound",
	// "settings:accessibility", "settings:notifications",
	// "settings:notification-access", "settings:app", "settings:location"
	// or an https link.
	OpenURL(url string) error
	// ShowApp brings the app to the front, on a page ("" = main page).
	ShowApp(page string)
	// Autostart reports whether SyncPods starts with the phone.
	Autostart() bool
	SetAutostart(on bool)
	// Language returns the system language tag, e.g. "ru-RU".
	Language() string
	// Quit stops the service and closes the app.
	Quit()

	// Speak reads text aloud with the system text-to-speech engine. lang
	// is a language code such as "ru". It returns at once.
	Speak(text, lang string)
	// WatchAlerts starts or stops reporting notifications with OnAlert and
	// OnAlertEnded (only while a feature needs them).
	WatchAlerts(on bool)
	// AnswerCall answers the ringing call; DeclineCall declines it.
	AnswerCall() error
	DeclineCall() error
	// UpdateStatus shows the AirPods' status in the ongoing notification
	// and the home screen widget. status is a JSON object:
	//
	//	{"device": true, "connected": true, "title": "AirPods Pro",
	//	 "text": "L 80% · R 75% · Case 60%",
	//	 "parts": [{"label": "Left", "level": 80, "charging": false}, ...],
	//	 "noise": {"mode": "anc", "modes": [{"id": "transparency",
	//	           "label": "Transparency"}, ...]}}
	//
	// device is false when no AirPods are known (title is then "No
	// AirPods"); parts is empty while the levels are unknown; noise is there
	// while the AirPods take noise control commands (see SetNoiseMode).
	UpdateStatus(status string)
}

// Socket is a connected packet socket (an Android BluetoothSocket). Read
// returns exactly one packet.
type Socket interface {
	Read() ([]byte, error)
	Write(p []byte) error
	Close() error
}

type instance struct {
	be      *backend
	eng     *core.Engine
	srv     *server.Server
	cancel  context.CancelFunc
	done    chan struct{}
	closeFn func()
}

var (
	mu      sync.Mutex
	running *instance
)

// Start starts SyncPods. dataDir is the app's private files directory. It
// does nothing when SyncPods already runs.
func Start(host Host, dataDir string) error {
	mu.Lock()
	defer mu.Unlock()
	if running != nil {
		return nil
	}
	if host == nil {
		return errors.New("no host")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	log, closeFn := newLogger(dataDir)
	be := newBackend(host, log)
	eng := core.NewEngine(be, core.NewSettingsStore(dataDir), log, version)
	srv, err := server.New(eng, ui.FS(), 0, log)
	if err != nil {
		closeFn()
		return fmt.Errorf("UI server: %w", err)
	}
	eng.SetUI(mobileUI{host: host})

	ctx, cancel := context.WithCancel(context.Background())
	inst := &instance{be: be, eng: eng, srv: srv, cancel: cancel, done: make(chan struct{}), closeFn: closeFn}
	go func() {
		if err := srv.Serve(); err != nil {
			log.Error("UI server stopped", "err", err)
		}
	}()
	go reportStatus(ctx, eng, host)
	go func() {
		defer close(inst.done)
		if err := eng.Run(ctx); err != nil {
			log.Error("engine stopped", "err", err)
		}
	}()
	running = inst
	log.Info("SyncPods started", "version", version, "platform", "android", "port", srv.Port())
	return nil
}

// Stop stops SyncPods.
func Stop() {
	mu.Lock()
	inst := running
	running = nil
	mu.Unlock()
	if inst == nil {
		return
	}
	inst.cancel()
	ctx, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	_ = inst.srv.Shutdown(ctx)
	select {
	case <-inst.done:
	case <-ctx.Done():
	}
	inst.closeFn()
}

// PageURL returns the authenticated address of the UI, or "" when
// SyncPods is not running.
func PageURL() string {
	mu.Lock()
	defer mu.Unlock()
	if running == nil {
		return ""
	}
	return running.srv.PageURL("/")
}

// AppVersion returns the SyncPods version.
func AppVersion() string { return version }

// SetNoiseMode switches the AirPods to a listening mode: "off",
// "transparency", "adaptive" or "anc". The notification's buttons and the
// Quick Settings tile call it (not on the main thread: it waits for the
// AirPods). It fails while their control channel is closed.
func SetNoiseMode(mode string) error {
	mu.Lock()
	inst := running
	mu.Unlock()
	if inst == nil {
		return errors.New("SyncPods is not running")
	}
	args, err := json.Marshal(map[string]string{"mode": mode})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return inst.eng.Command(ctx, "setListeningMode", args)
}

func current() *backend {
	mu.Lock()
	defer mu.Unlock()
	if running == nil {
		return nil
	}
	return running.be
}

// OnAdapter reports the Bluetooth adapter state. problem, when not empty,
// explains to the user why AirPods can't be seen (a missing permission).
func OnAdapter(present, powered bool, name, problem string) {
	if b := current(); b != nil {
		b.push(platform.Adapter{Present: present, Powered: powered, Name: name, Error: problem})
	}
}

// OnDevice reports a bonded or connected Bluetooth device. audio is true
// for headphones (major class AUDIO_VIDEO); hasAAP when its SDP records
// list the AirPods control service.
func OnDevice(address, name string, connected, paired, audio, hasAAP bool) {
	if b := current(); b != nil {
		b.onDevice(address, name, connected, paired, audio, hasAAP)
	}
}

func (b *backend) onDevice(address, name string, connected, paired, audio, hasAAP bool) {
	addr := platform.NormalizeAddress(address)
	if !connected {
		b.resetFailures(addr) // try the control channel again next time
	}
	apple := hasAAP || models.LooksLikeAppleAudio(name)
	d := platform.Device{
		Address: addr, Name: name, Connected: connected, Paired: paired,
		Apple: apple, AAP: hasAAP, Audio: audio || apple,
	}
	b.mu.Lock()
	if id := b.productIDs[addr]; id != 0 {
		d.ProductID, d.Apple, d.Audio = id, true, true
	}
	b.devices[addr] = d
	b.mu.Unlock()
	b.push(d)
}

// OnDeviceID reports a device's Device ID record, which Android reads from
// the device (SDP) only on request, after it connected. source is where the
// vendor ID comes from (1: the Bluetooth SIG); AirPods and Beats report
// Apple's 0x004C. It tells the exact model, as on the desktop.
func OnDeviceID(address string, source, vendorID, productID int32) {
	if b := current(); b != nil {
		b.onDeviceID(address, source, vendorID, productID)
	}
}

func (b *backend) onDeviceID(address string, source, vendorID, productID int32) {
	if source != 1 || vendorID != models.AppleVendorID || productID <= 0 || productID > 0xFFFF {
		return
	}
	addr := platform.NormalizeAddress(address)
	id := uint16(productID)
	b.mu.Lock()
	b.productIDs[addr] = id
	d, ok := b.devices[addr]
	if ok {
		d.ProductID, d.Apple, d.Audio = id, true, true
		b.devices[addr] = d
	}
	b.mu.Unlock()
	if ok {
		b.push(d)
	}
}

// OnDeviceRemoved reports that a device was unpaired.
func OnDeviceRemoved(address string) {
	b := current()
	if b == nil {
		return
	}
	addr := platform.NormalizeAddress(address)
	b.mu.Lock()
	delete(b.devices, addr)
	b.mu.Unlock()
	b.push(platform.Device{Address: addr, Removed: true})
}

// OnHeadsetBattery reports the battery level a headset sent the phone over
// the hands-free profile (what Android's Bluetooth settings show): one
// level for both AirPods, or a negative value when unknown. SyncPods shows
// it while it sees no AirPods broadcasts.
func OnHeadsetBattery(address string, level int32) {
	if b := current(); b != nil {
		b.push(platform.HeadsetBattery{Address: platform.NormalizeAddress(address), Level: int(level)})
	}
}

// OnScan reports the BLE scan: state is "off", "running" or "failed" (then
// errorCode is ScanCallback's code); unfiltered while it runs without the
// hardware filter; locationOff when the location setting is off and the
// phone needs it for scan results.
func OnScan(state string, errorCode int32, unfiltered, locationOff bool) {
	if b := current(); b != nil {
		b.push(platform.Scan{State: state, Error: int(errorCode), Unfiltered: unfiltered, LocationOff: locationOff})
	}
}

// OnAdvertisement reports Apple manufacturer data (without the 0x004C
// company ID) received by the BLE scanner.
func OnAdvertisement(address string, rssi int32, data []byte) {
	if len(data) == 0 {
		return
	}
	if b := current(); b != nil {
		b.push(platform.Advertisement{
			Address: platform.NormalizeAddress(address),
			RSSI:    int(rssi),
			Data:    append([]byte(nil), data...),
			At:      time.Now(),
		})
	}
}

// OnAlert reports a notification: kind "call" for an incoming call (title
// is the caller) or "message" (title is the sender, app the app's name).
// key identifies the notification; a repeated report with the same key and
// text is not read aloud again.
func OnAlert(key, kind, app, title, body string) {
	if kind != platform.AlertCall && kind != platform.AlertMessage {
		return
	}
	if b := current(); b != nil {
		b.push(platform.Alert{Key: key, Kind: kind, App: app, Title: title, Body: body})
	}
}

// OnAlertEnded reports that a notification was removed, or that a call
// stopped ringing (answered, declined or missed).
func OnAlertEnded(key string) {
	if b := current(); b != nil {
		b.push(platform.AlertEnded{Key: key})
	}
}

// OnPermissions reports what SyncPods may do: read notifications
// (notification access), and answer or decline calls (callsSupported: the
// phone has the API, Android 9+; callPermission: the user allowed it).
func OnPermissions(notificationAccess, callsSupported, callPermission bool) {
	b := current()
	if b == nil {
		return
	}
	b.mu.Lock()
	changed := b.noteAccess != notificationAccess || b.callsSupported != callsSupported ||
		b.callPermission != callPermission
	b.noteAccess, b.callsSupported, b.callPermission = notificationAccess, callsSupported, callPermission
	b.mu.Unlock()
	if changed {
		b.push(platform.CapsChanged{})
	}
}

// newLogger writes to syncpods.log in dataDir and to stderr (logcat).
func newLogger(dir string) (*slog.Logger, func()) {
	path := filepath.Join(dir, "syncpods.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(path, path+".old")
	}
	var w io.Writer = os.Stderr
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		w = io.MultiWriter(f, os.Stderr)
	}
	log := slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
	return log, func() {
		if f != nil {
			f.Close()
		}
	}
}

// ---------------------------------------------------------------------------
// platform.Backend on top of Host

// maxAAPFailures: many Android Bluetooth stacks refuse the AirPods control
// channel (usually fixed only with root). After this many failed attempts
// the channel is reported as unsupported until the AirPods reconnect.
const maxAAPFailures = 3

type backend struct {
	host Host
	log  *slog.Logger
	in   chan platform.Event

	mu       sync.Mutex
	failures map[string]int
	// devices holds the last report of each classic device, so a product
	// ID read later (OnDeviceID) goes out with it.
	devices    map[string]platform.Device
	productIDs map[string]uint16
	// Reported by OnPermissions.
	noteAccess     bool
	callsSupported bool
	callPermission bool
}

func newBackend(host Host, log *slog.Logger) *backend {
	return &backend{host: host, log: log, in: make(chan platform.Event, 512), failures: map[string]int{},
		devices: map[string]platform.Device{}, productIDs: map[string]uint16{}}
}

func (b *backend) push(ev platform.Event) {
	select {
	case b.in <- ev:
	default:
		b.log.Warn("event queue full, event dropped")
	}
}

func (b *backend) Name() string { return "android" }

func (b *backend) Caps() platform.Caps {
	b.mu.Lock()
	notes, calls, allowed := b.noteAccess, b.callsSupported, b.callPermission
	b.mu.Unlock()
	c := platform.Caps{
		AAP:           true,
		AAPNote:       "android",
		BLE:           true,
		Media:         true,
		Volume:        true,
		Notifications: true,
		Autostart:     true,
		Announce:      true,
		AnnounceCalls: true,
		CallControl:   calls,
	}
	if !notes {
		c.AnnounceSetup = "notification-access"
	}
	switch {
	case !notes:
		c.CallSetup = "notification-access" // to see that a call is ringing
	case !allowed:
		c.CallSetup = "permission"
	}
	return c
}

func (b *backend) Run(ctx context.Context, events chan<- platform.Event) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-b.in:
			select {
			case events <- ev:
			case <-ctx.Done():
				return nil
			}
		}
	}
}

func (b *backend) SetScanning(on bool) { b.host.SetScanning(on) }

func (b *backend) resetFailures(addr string) {
	b.mu.Lock()
	delete(b.failures, addr)
	b.mu.Unlock()
}

func (b *backend) fail(addr string, all bool) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if all {
		b.failures[addr] = maxAAPFailures
	} else {
		b.failures[addr]++
	}
	return b.failures[addr]
}

func (b *backend) OpenAAP(ctx context.Context, address string) (aap.Transport, error) {
	addr := platform.NormalizeAddress(address)
	b.mu.Lock()
	n := b.failures[addr]
	b.mu.Unlock()
	if n >= maxAAPFailures {
		return nil, fmt.Errorf("%w: the phone refused the control channel", platform.ErrNotSupported)
	}

	type result struct {
		s   Socket
		err error
	}
	ch := make(chan result, 1)
	go func() {
		s, err := b.host.OpenAAP(addr)
		ch <- result{s, err}
	}()
	var r result
	select {
	case r = <-ch:
	case <-ctx.Done():
		go func() {
			if r := <-ch; r.s != nil {
				_ = r.s.Close()
			}
		}()
		return nil, ctx.Err()
	}
	if r.err != nil {
		msg := r.err.Error()
		if strings.Contains(strings.ToLower(msg), "unsupported") || b.fail(addr, false) >= maxAAPFailures {
			b.fail(addr, true)
			return nil, fmt.Errorf("%w: %s", platform.ErrNotSupported, msg)
		}
		return nil, r.err
	}
	if r.s == nil {
		return nil, errors.New("no socket")
	}
	b.resetFailures(addr)
	return transport{r.s}, nil
}

func (b *backend) Connect(ctx context.Context, address string) error {
	return platform.ErrNotSupported // Android keeps connections to system apps
}

func (b *backend) Disconnect(ctx context.Context, address string) error {
	return platform.ErrNotSupported
}

func (b *backend) Media() platform.Media   { return media{b.host} }
func (b *backend) Volume() platform.Volume { return volume{b.host} }

func (b *backend) Notify(n platform.Notification) error {
	b.host.ShowNotification(n.Tag, n.Title, n.Body)
	return nil
}

func (b *backend) Autostart() (bool, error)   { return b.host.Autostart(), nil }
func (b *backend) SetAutostart(on bool) error { b.host.SetAutostart(on); return nil }
func (b *backend) OpenURL(url string) error   { return b.host.OpenURL(url) }
func (b *backend) SystemLanguage() string     { return b.host.Language() }

// platform.Speaker, platform.AlertWatcher and platform.CallController.

func (b *backend) Speak(text, lang string) error { b.host.Speak(text, lang); return nil }
func (b *backend) WatchAlerts(on bool)           { b.host.WatchAlerts(on) }
func (b *backend) AnswerCall() error             { return b.host.AnswerCall() }
func (b *backend) DeclineCall() error            { return b.host.DeclineCall() }

type transport struct{ s Socket }

func (t transport) ReadPacket() ([]byte, error) { return t.s.Read() }
func (t transport) WritePacket(p []byte) error  { return t.s.Write(p) }
func (t transport) Close() error                { return t.s.Close() }

type media struct{ host Host }

func (m media) PauseIfPlaying() (bool, any, error) {
	if !m.host.IsPlaying() {
		return false, nil, nil
	}
	if err := m.host.MediaCommand(string(platform.MediaPause)); err != nil {
		return false, nil, err
	}
	return true, true, nil
}

func (m media) Resume(any) error { return m.host.MediaCommand(string(platform.MediaPlay)) }

func (m media) Command(cmd platform.MediaCommand) error { return m.host.MediaCommand(string(cmd)) }

type volume struct{ host Host }

func (v volume) Volume() (float64, error) {
	x := v.host.Volume()
	if x < 0 {
		return 0, errors.New("volume unavailable")
	}
	return x, nil
}

func (v volume) SetVolume(x float64) error { return v.host.SetVolume(min(1, max(0, x))) }
func (v volume) Balance() (float64, error) { return 0, platform.ErrNotSupported }
func (v volume) SetBalance(float64) error  { return platform.ErrNotSupported }

// mobileUI: the Android app has no pop-up window; the engine sends a
// heads-up notification instead.
type mobileUI struct{ host Host }

func (u mobileUI) ShowMain()                     { u.host.ShowApp("") }
func (u mobileUI) ShowPopup(core.PopupInfo) bool { return false }
func (u mobileUI) SupportsPopup() bool           { return false }
func (u mobileUI) Quit()                         { go u.host.Quit() }
