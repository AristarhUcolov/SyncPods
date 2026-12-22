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

// ErrCancelled is returned when the user declined, for example when Windows
// asked for administrator rights.
var ErrCancelled = errors.New("cancelled")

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

// Alert kinds.
const (
	AlertCall    = "call"
	AlertMessage = "message"
)

// Alert is an incoming call or message that SyncPods may read aloud while
// the AirPods are worn, like Siri's Announce Calls and Announce
// Notifications.
type Alert struct {
	// Key identifies the alert; AlertEnded carries the same key.
	Key   string
	Kind  string // AlertCall or AlertMessage
	App   string // app name, e.g. "Telegram"
	Title string // caller or sender
	Body  string // message text; empty for calls
}

// AlertEnded reports that a call stopped ringing or a notification went away.
type AlertEnded struct{ Key string }

// CapsChanged asks the engine to read Caps again (a permission was granted
// or revoked).
type CapsChanged struct{}

// HeadsetBattery is the battery level a headset reported to the system over
// the hands-free profile, the level Android shows in its Bluetooth
// settings. AirPods report one level for both earbuds, in 10% steps.
type HeadsetBattery struct {
	Address string
	Level   int // 0–100; anything else means unknown
}

// Scan states.
const (
	ScanOff     = "off"
	ScanRunning = "running"
	ScanFailed  = "failed"
)

// Scan reports the BLE scan of a backend that runs it on its own (Android),
// so the UI can say why no AirPods broadcasts arrive.
type Scan struct {
	State string // ScanOff, ScanRunning or ScanFailed
	// Error is the system's error code when State is ScanFailed.
	Error int
	// Unfiltered: the scan runs without the hardware filter, which delivered
	// nothing on this phone. Such a scan pauses while the screen is off.
	Unfiltered bool
	// LocationOff: the location setting is off and this phone needs it for
	// scan results.
	LocationOff bool
}

func (Advertisement) platformEvent()  {}
func (Device) platformEvent()         {}
func (Adapter) platformEvent()        {}
func (Alert) platformEvent()          {}
func (AlertEnded) platformEvent()     {}
func (CapsChanged) platformEvent()    {}
func (HeadsetBattery) platformEvent() {}
func (Scan) platformEvent()           {}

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

	// Announce: messages can be read aloud (the backend is a Speaker and
	// reports Alert events).
	Announce bool `json:"announce"`
	// AnnounceCalls: incoming calls are reported too (phones).
	AnnounceCalls bool `json:"announceCalls"`
	// AnnounceSetup names what the user still has to allow before
	// announcements work ("notification-access"); empty when ready.
	AnnounceSetup string `json:"announceSetup,omitempty"`
	// CallControl: a ringing call can be answered or declined (head
	// gestures); the backend is a CallController.
	CallControl bool `json:"callControl"`
	// CallSetup names what the user still has to allow ("permission").
	CallSetup string `json:"callSetup,omitempty"`
	// AudioShare: the system audio can play on two headphones at once; the
	// backend is an AudioSharer.
	AudioShare bool `json:"audioShare"`
	// ATT: the backend is an ATTOpener (Transparency customization, hearing
	// aid, Loud Sound Reduction).
	ATT bool `json:"att"`
	// ATTSetup names what is still missing before AirPods answer on the
	// ATT channel ("device-id": the adapter must present Apple's Device ID).
	ATTSetup string `json:"attSetup,omitempty"`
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

// Speaker reads announcements aloud through the current audio output.
type Speaker interface {
	// Speak says text in the language lang ("en", "ru"). It may return
	// before the speech ends.
	Speak(text, lang string) error
}

// AlertWatcher is implemented by backends that watch for alerts only while
// announcements are enabled (reading notifications is private).
type AlertWatcher interface {
	WatchAlerts(on bool)
}

// CallController answers or declines the ringing phone call.
type CallController interface {
	AnswerCall() error
	DeclineCall() error
}

// AudioOutput is an audio output device of the system.
type AudioOutput struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Bluetooth bool   `json:"bluetooth"`
	// Address is set for Bluetooth outputs.
	Address string `json:"address,omitempty"`
}

// AudioSharer plays the system audio on several outputs at once, like
// sharing audio with a second pair of AirPods.
type AudioSharer interface {
	AudioOutputs() ([]AudioOutput, error)
	// Sharing returns the IDs of the outputs that play together, or nil.
	Sharing() []string
	StartSharing(ids []string) error
	StopSharing() error
}

// ATTOpener opens the Attribute Protocol channel (L2CAP PSM 31 over
// Bluetooth Classic) to a connected device. AirPods answer on it only when
// the host's Device ID names Apple as the vendor.
type ATTOpener interface {
	OpenATT(ctx context.Context, address string) (aap.Transport, error)
}

// DemoController is implemented by the demo backend to simulate events.
type DemoController interface {
	DemoAction(action string) error
}

// DriverSetup is implemented by backends whose control channel needs a
// driver that SyncPods installs itself (Windows: docs/DRIVER.md).
type DriverSetup interface {
	// DriverStatus tells where the system stands. It is quick and changes
	// nothing.
	DriverStatus() DriverStatus
	// DriverAction runs one step of the setup (DriverFirmware, ...). Steps
	// that need administrator rights ask for them: ErrCancelled when the
	// user says no, a *DriverError when the step failed.
	DriverAction(ctx context.Context, action string) error
}

// Driver setup steps.
const (
	// DriverFirmware restarts into the UEFI settings, where the user turns
	// Secure Boot off (or back on).
	DriverFirmware = "firmware"
	// DriverTestMode turns test mode on, from the next restart.
	DriverTestMode = "testmode"
	// DriverInstall installs the driver, or installs it again.
	DriverInstall = "install"
	// DriverRemove removes the driver and turns test mode off.
	DriverRemove = "remove"
	// DriverRestart restarts the computer.
	DriverRestart = "restart"
)

// DriverStatus is where the system stands with the driver.
type DriverStatus struct {
	// Bundled: this build of SyncPods carries the driver for this computer.
	Bundled bool `json:"bundled"`
	// SecureBoot is "on", "off" or "none" (the computer has no Secure Boot).
	SecureBoot string `json:"secureBoot"`
	// TestMode: Windows started in test mode, so it loads test-signed
	// drivers.
	TestMode bool `json:"testMode"`
	// Restart is what the next restart changes: "testmode-on",
	// "testmode-off", or "" when nothing waits for one.
	Restart string `json:"restart,omitempty"`
	// Installed: the driver is installed. Problem is its Device Manager
	// problem code when Windows doesn't start it (52: the signature was
	// refused).
	Installed bool `json:"installed"`
	Problem   int  `json:"problem,omitempty"`
	// Update: this build of SyncPods carries a newer driver than the one
	// installed.
	Update bool `json:"update,omitempty"`
	// Paired: paired headphones offer the AirPods control service, which
	// the driver serves.
	Paired bool `json:"paired"`
	// Other names another driver serving that service (another app's): only
	// one can.
	Other string `json:"other,omitempty"`
}

// DriverError tells why a setup step failed. Code is one of
//
//	secure-boot  Secure Boot is on, so test mode can't be turned on
//	test-mode    Windows didn't start in test mode
//	missing      this build of SyncPods doesn't carry the driver
//	firmware     the computer can't restart into its UEFI settings by itself
//	bitlocker    BitLocker could not be paused
//	failed       anything else; Detail says what
type DriverError struct {
	Code   string
	Detail string
}

func (e *DriverError) Error() string {
	if e.Detail == "" {
		return "driver setup: " + e.Code
	}
	return "driver setup: " + e.Code + ": " + e.Detail
}

// NormalizeAddress returns an upper-case, colon separated address.
func NormalizeAddress(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	return strings.NewReplacer("-", ":", "_", ":").Replace(s)
}
