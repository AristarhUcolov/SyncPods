// Package platform defines what SyncPods needs from the operating system.
// Each OS (Windows, Linux, Android, demo) provides a Backend; the core engine
// is platform independent.
package platform

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
)

// ErrNotSupported is returned for features the platform cannot provide.
var ErrNotSupported = errors.New("not supported on this platform")

// Event is sent by a backend to the engine.
type Event interface{ platformEvent() }

// Advertisement is an Apple BLE advertisement.
type Advertisement struct {
	Address string    // "AA:BB:CC:DD:EE:FF"
	RSSI    int       // dBm
	Data    []byte    // Apple manufacturer data, without the 0x004C company ID
	At      time.Time // receive time
}

// Device describes a Bluetooth Classic device known to the system.
type Device struct {
	Address   string
	Name      string
	Connected bool
	Paired    bool
	// Apple is true when the vendor is Apple (DID record) or the name looks
	// like AirPods/Beats.
	Apple bool
	// ProductID comes from the DID record (0 when unknown).
	ProductID uint16
	// AAP is true when the device advertises the AAP service UUID.
	AAP bool
	// Audio is true for headphones/headsets.
	Audio bool
	// Removed is true when the device disappeared from the system.
	Removed bool
}

// Adapter describes the Bluetooth adapter.
type Adapter struct {
	Present bool
	Powered bool
	Name    string
	Error   string
}

func (Advertisement) platformEvent() {}
func (Device) platformEvent()        {}
func (Adapter) platformEvent()       {}

// Caps lists what a backend can do. It is sent to the UI.
type Caps struct {
	// AAP: the platform can open the L2CAP control channel (noise control,
	// rename, exact battery, ...).
	AAP bool `json:"aap"`
	// AAPNote explains why AAP is unavailable or limited ("windows",
	// "android-root", ...).
	AAPNote        string `json:"aapNote,omitempty"`
	BLE            bool   `json:"ble"`
	Media          bool   `json:"media"`
	Volume         bool   `json:"volume"`
	Balance        bool   `json:"balance"`
	ConnectControl bool   `json:"connectControl"`
	Notifications  bool   `json:"notifications"`
	Autostart      bool   `json:"autostart"`
	Demo           bool   `json:"demo"`
}

// MediaCommand is a remote control command for the active media player.
type MediaCommand string

const (
	MediaPlayPause MediaCommand = "playpause"
	MediaPlay      MediaCommand = "play"
	MediaPause     MediaCommand = "pause"
	MediaNext      MediaCommand = "next"
	MediaPrevious  MediaCommand = "previous"
)

// Media controls media playback on the host (used by automatic ear detection).
type Media interface {
	// PauseIfPlaying pauses playback when something is playing. The token is
	// passed back to Resume so that exactly the paused players are resumed.
	PauseIfPlaying() (paused bool, token any, err error)
	Resume(token any) error
	Command(cmd MediaCommand) error
}

// Volume controls the output volume (conversation awareness ducking, balance).
type Volume interface {
	Volume() (float64, error) // 0..1
	SetVolume(v float64) error
	Balance() (float64, error) // -1 (left) .. +1 (right)
	SetBalance(b float64) error
}

// Notification is a desktop/system notification.
type Notification struct {
	// Tag lets a later notification replace an earlier one with the same tag.
	Tag   string
	Title string
	Body  string
}

// Backend is implemented by every platform.
type Backend interface {
	Name() string
	Caps() Caps
	// Run watches the adapter, Classic devices and BLE advertisements and
	// sends events until ctx is cancelled.
	Run(ctx context.Context, events chan<- Event) error
	// SetScanning enables or disables BLE scanning.
	SetScanning(on bool)
	// OpenAAP opens the AAP control channel to a connected device.
	OpenAAP(ctx context.Context, address string) (aap.Transport, error)
	Connect(ctx context.Context, address string) error
	Disconnect(ctx context.Context, address string) error
	// Media and Volume may return nil when unsupported.
	Media() Media
	Volume() Volume
	Notify(n Notification) error
	Autostart() (bool, error)
	SetAutostart(on bool) error
	OpenURL(url string) error
	// SystemLanguage returns a BCP 47-ish tag such as "ru-RU" or "en_US".
	SystemLanguage() string
}

// DemoController is implemented by the demo backend to simulate events.
type DemoController interface {
	DemoAction(action string) error
}

// NormalizeAddress returns an upper-case, colon separated address.
func NormalizeAddress(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	return strings.NewReplacer("-", ":", "_", ":").Replace(s)
}
