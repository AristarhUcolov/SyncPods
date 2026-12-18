//go:build linux

package linux

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Backend implements platform.Backend for Linux.
//
// What Linux allows (without root):
//   - BlueZ over the system D-Bus: adapter state, paired/connected devices,
//     BLE advertisements (battery, ear detection, case lid), connect and
//     disconnect.
//   - L2CAP sockets: the AAP control channel, i.e. noise control,
//     conversation awareness, rename, exact battery, head tracking...
//   - MPRIS (media), pactl/wpctl (volume, balance), desktop notifications.
type Backend struct {
	log      *slog.Logger
	session  *sessionBus
	media    *mpris
	audio    *audioCtl
	notifier *notifier
	scanKick chan struct{}

	// Only used by the Run goroutine.
	sent        map[string]platform.Device // last Device event per address
	lastAdapter platform.Adapter
	adapterSet  bool

	mu       sync.Mutex
	wantScan bool
	conn     *dbus.Conn                 // system bus, while Run is connected
	paths    map[string]dbus.ObjectPath // device address -> BlueZ object path
	adapter  dbus.ObjectPath            // adapter in use
}

// New creates the Linux backend. Buses are connected lazily.
func New(log *slog.Logger) *Backend {
	s := &sessionBus{}
	return &Backend{
		log:      log,
		session:  s,
		media:    &mpris{log: log, bus: s},
		audio:    newAudioCtl(log),
		notifier: newNotifier(log, s),
		scanKick: make(chan struct{}, 1),
		sent:     map[string]platform.Device{},
		paths:    map[string]dbus.ObjectPath{},
	}
}

func (b *Backend) Name() string { return "linux" }

func (b *Backend) Caps() platform.Caps {
	return platform.Caps{
		AAP:            true,
		BLE:            true,
		Media:          true,
		Volume:         b.audio.available(),
		Balance:        b.audio.pactl != "",
		ConnectControl: true,
		Notifications:  true,
		Autostart:      true,
	}
}

// Run talks to BlueZ until ctx ends, reconnecting to the system bus when
// the connection is lost.
func (b *Backend) Run(ctx context.Context, events chan<- platform.Event) error {
	delay := time.Second
	for {
		start := time.Now()
		err := b.runBluez(ctx, events)
		if ctx.Err() != nil {
			return nil
		}
		b.log.Warn("BlueZ watcher stopped, retrying", "err", err, "in", delay)
		if time.Since(start) > time.Minute {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, 15*time.Second)
	}
}

// SetScanning turns BLE discovery on or off.
func (b *Backend) SetScanning(on bool) {
	b.mu.Lock()
	b.wantScan = on
	b.mu.Unlock()
	select {
	case b.scanKick <- struct{}{}:
	default:
	}
}

func (b *Backend) scanWanted() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.wantScan
}

// OpenAAP opens the AAP L2CAP channel (PSM 0x1001) to a connected device.
func (b *Backend) OpenAAP(ctx context.Context, address string) (aap.Transport, error) {
	c, err := dialL2CAP(ctx, address, aap.PSM, 12*time.Second)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (b *Backend) Connect(ctx context.Context, address string) error {
	return b.deviceCall(ctx, address, "Connect")
}

func (b *Backend) Disconnect(ctx context.Context, address string) error {
	return b.deviceCall(ctx, address, "Disconnect")
}

func (b *Backend) deviceCall(ctx context.Context, address, method string) error {
	address = platform.NormalizeAddress(address)
	b.mu.Lock()
	conn, path, adapter := b.conn, b.paths[address], b.adapter
	b.mu.Unlock()
	if conn == nil {
		return errors.New("the Bluetooth service (BlueZ) is not available")
	}
	if path == "" {
		if adapter == "" {
			return errors.New("no Bluetooth adapter")
		}
		path = dbus.ObjectPath(string(adapter) + "/dev_" + strings.ReplaceAll(address, ":", "_"))
	}
	err := conn.Object(bluezService, path).CallWithContext(ctx, ifaceDevice+"."+method, 0).Err
	switch {
	case err == nil:
		return nil
	case method == "Connect" && dbusErrorIs(err, "org.bluez.Error.AlreadyConnected"):
		return nil
	case method == "Disconnect" && dbusErrorIs(err, "org.bluez.Error.NotConnected"):
		return nil
	}
	return err
}

func (b *Backend) Media() platform.Media { return b.media }

func (b *Backend) Volume() platform.Volume {
	if !b.audio.available() {
		return nil
	}
	return b.audio
}

func (b *Backend) Notify(n platform.Notification) error {
	b.notifier.show(n)
	return nil
}

func (b *Backend) SystemLanguage() string { return languageFromEnv(os.Getenv) }

// dbusErrorIs reports whether err is the D-Bus error with the given name.
func dbusErrorIs(err error, name string) bool {
	var e dbus.Error
	if errors.As(err, &e) {
		return e.Name == name
	}
	var pe *dbus.Error
	return errors.As(err, &pe) && pe.Name == name
}

// sessionBus is the lazily connected session bus shared by media control
// and notifications.
type sessionBus struct {
	mu   sync.Mutex
	conn *dbus.Conn
}

func (s *sessionBus) get() (*dbus.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil && s.conn.Connected() {
		return s.conn, nil
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	s.conn = conn
	return conn, nil
}
