//go:build windows

// Package win is the Windows platform backend.
//
// What Windows allows:
//   - BLE advertisements (WinRT watcher): battery, ear detection, case lid.
//   - Paired/connected Classic devices (BluetoothApis).
//   - Media keys, Core Audio volume/balance/peak meter, toast notifications.
//
// What it does not allow: user-mode L2CAP sockets. AAP (noise control,
// rename, ...) therefore goes through the SyncPods driver (driver/windows,
// aapdriver.go); without it AAP is reported as unsupported.
package win

import (
	"context"
	"log/slog"
	"sync"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Backend implements platform.Backend for Windows.
type Backend struct {
	log    *slog.Logger
	scanCh chan bool
	audio  *audioService
	media  *mediaControl
	toasts *notifier

	mu           sync.Mutex
	events       chan<- platform.Event
	adapter      platform.Adapter
	adapterSet   bool
	radioName    string
	radioChecked bool   // the Classic poller ran at least once
	radioSeen    bool   // a radio was found at least once
	radioGone    bool   // ...but it is not listed now (Bluetooth turned off)
	bleOff       bool   // the BLE watcher reported that the radio is off
	bleErr       string // other BLE watcher problems
	aapOK        bool   // the SyncPods driver can open the control channel
	aapNote      string // ...and if not, why (Caps.AAPNote)
}

// New creates the Windows backend.
func New(log *slog.Logger) *Backend {
	a := newAudioService(log)
	b := &Backend{
		log:    log,
		scanCh: make(chan bool, 1),
		audio:  a,
		media:  &mediaControl{audio: a},
		toasts: newNotifier(log),
	}
	b.aapOK, b.aapNote = aapDriverState(aapDriverInstalled(), aapNodes())
	return b
}

func (b *Backend) Name() string { return "windows" }

func (b *Backend) Caps() platform.Caps {
	b.mu.Lock()
	aapOK, aapNote := b.aapOK, b.aapNote
	b.mu.Unlock()
	return platform.Caps{
		AAP:           aapOK,
		AAPNote:       aapNote,
		BLE:           true,
		Media:         true,
		Volume:        true,
		Balance:       floatArgsSupported,
		Notifications: true,
		Autostart:     true,
	}
}

// Run watches BLE advertisements and Classic devices until ctx ends.
func (b *Backend) Run(ctx context.Context, events chan<- platform.Event) error {
	b.mu.Lock()
	b.events = events
	b.mu.Unlock()
	go b.bleLoop(ctx, events)
	b.classicLoop(ctx, events)
	return nil
}

// SetScanning turns the BLE watcher on or off.
func (b *Backend) SetScanning(on bool) {
	select {
	case <-b.scanCh:
	default:
	}
	b.scanCh <- on
}

func (b *Backend) Connect(ctx context.Context, address string) error { return platform.ErrNotSupported }

func (b *Backend) Disconnect(ctx context.Context, address string) error {
	return platform.ErrNotSupported
}

func (b *Backend) Media() platform.Media   { return b.media }
func (b *Backend) Volume() platform.Volume { return b.audio }

func (b *Backend) Notify(n platform.Notification) error {
	b.toasts.show(n)
	return nil
}

// updateAdapter merges what the Classic poller and the BLE watcher know
// about the radio and sends an Adapter event when it changed.
func (b *Backend) updateAdapter(f func()) {
	b.mu.Lock()
	f()
	if !b.radioChecked {
		b.mu.Unlock()
		return
	}
	a := platform.Adapter{
		Present: b.radioSeen,
		Powered: b.radioSeen && !b.radioGone && !b.bleOff,
		Name:    b.radioName,
		Error:   b.bleErr,
	}
	changed := !b.adapterSet || a != b.adapter
	b.adapter, b.adapterSet = a, true
	ev := b.events
	b.mu.Unlock()
	if changed && ev != nil {
		ev <- a
	}
}
