package core

import (
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/ble"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// State is the complete snapshot sent to the UI.
type State struct {
	Version        string          `json:"version"`
	Platform       string          `json:"platform"`
	Caps           platform.Caps   `json:"caps"`
	Popup          bool            `json:"popupSupported"`
	Adapter        AdapterState    `json:"adapter"`
	Device         *Device         `json:"device"`
	Nearby         []Nearby        `json:"nearby"`
	Classic        []ClassicDevice `json:"classic"`
	Settings       Settings        `json:"settings"`
	SystemLanguage string          `json:"systemLanguage"`
	Language       string          `json:"language"`
	Autostart      bool            `json:"autostart"`
	Audio          *AudioState     `json:"audio,omitempty"`
	Share          *ShareState     `json:"share,omitempty"`
	// Gestures is true while SyncPods listens for head gestures (a call is
	// ringing, or the user is trying them out).
	Gestures *GestureState `json:"gestures,omitempty"`
	// KeyCode carries the AirPods' broadcast keys to another install.
	KeyCode string `json:"keyCode,omitempty"`
	// Scan is set on platforms that report their BLE scan (Android).
	Scan *ScanState `json:"scan,omitempty"`
	// Driver is set on platforms where SyncPods installs a driver for the
	// control channel (Windows).
	Driver *DriverState `json:"driver,omitempty"`
}

// ScanState describes the BLE scan (see platform.Scan).
type ScanState struct {
	State       string `json:"state"`
	Error       int    `json:"error,omitempty"`
	Unfiltered  bool   `json:"unfiltered,omitempty"`
	LocationOff bool   `json:"locationOff,omitempty"`
}

// AdapterState describes the Bluetooth adapter.
type AdapterState struct {
	Known   bool   `json:"known"`
	Present bool   `json:"present"`
	Powered bool   `json:"powered"`
	Name    string `json:"name,omitempty"`
	Error   string `json:"error,omitempty"`
}

// AAP connection states.
const (
	AAPUnavailable = "unavailable"
	AAPConnecting  = "connecting"
	AAPConnected   = "connected"
	AAPError       = "error"
)

// Device is the active AirPods.
type Device struct {
	Address      string          `json:"address"`
	Name         string          `json:"name"`
	Connected    bool            `json:"connected"`
	Nearby       bool            `json:"nearby"`
	AAP          string          `json:"aap"`
	AAPError     string          `json:"aapError,omitempty"`
	Model        models.Model    `json:"model"`
	ModelSource  string          `json:"modelSource"`
	Battery      Battery         `json:"battery"`
	TimeLeft     *TimeLeft       `json:"timeLeft,omitempty"`
	Ear          Ear             `json:"ear"`
	LidOpen      *bool           `json:"lidOpen,omitempty"`
	Color        string          `json:"color,omitempty"`
	Controls     Controls        `json:"controls"`
	Info         *aap.DeviceInfo `json:"info,omitempty"`
	RSSI         int             `json:"rssi,omitempty"`
	LastSeen     time.Time       `json:"lastSeen"`
	HeadTracking bool            `json:"headTracking"`
	Speaking     bool            `json:"speaking"`
	Resolved     bool            `json:"resolved"`
	// Read over ATT (Linux with Apple's Device ID); nil until then.
	Transparency       *TransparencyView `json:"transparency,omitempty"`
	HearingAidSettings *HearingAidView   `json:"hearingAidSettings,omitempty"`
	LoudSoundReduction *bool             `json:"loudSoundReduction,omitempty"`
}

// BatteryPart is the battery of one component.
type BatteryPart struct {
	Level     int  `json:"level"`
	Charging  bool `json:"charging"`
	Available bool `json:"available"`
	// Optimized: on the charger, but optimized charging holds the level
	// below 100% for now.
	Optimized bool `json:"optimized,omitempty"`
	// LastKnown: not reported now; Level is the last level reported, at
	// Seen. AirPods tell the case's charge only while one of them is
	// inside. The part stays unavailable: only the UI shows it, marked.
	LastKnown bool      `json:"lastKnown,omitempty"`
	Seen      time.Time `json:"seen,omitzero"`
}

// Battery holds all battery levels of a device.
type Battery struct {
	Left   BatteryPart `json:"left"`
	Right  BatteryPart `json:"right"`
	Case   BatteryPart `json:"case"`
	Single BatteryPart `json:"single"`
	// Source: aap, ble, ble-exact, hfp (one level the AirPods reported to
	// the system, in Single) or "" while unknown.
	Source  string    `json:"source"`
	Updated time.Time `json:"updated"`
}

func unknownBattery() Battery {
	u := BatteryPart{Level: -1}
	return Battery{Left: u, Right: u, Case: u, Single: u}
}

func partFromPod(p ble.Pod) BatteryPart {
	return BatteryPart{Level: p.Battery, Charging: p.Charging, Available: p.Battery >= 0}
}

// lastKnown keeps a part's last level, reported at prevAt, when the next
// report leaves it out: AirPods tell the case's charge only while one of
// them is inside, so it would vanish as soon as both are in the ears.
func lastKnown(prev BatteryPart, prevAt time.Time, next BatteryPart) BatteryPart {
	switch {
	case next.Available || prev.Level < 0 || prev.Level > 100:
		return next
	case prev.Available:
		return BatteryPart{Level: prev.Level, LastKnown: true, Seen: prevAt}
	case prev.LastKnown:
		return prev
	}
	return next
}

// Ear positions.
const (
	EarIn      = "ear"
	EarOut     = "out"
	EarCase    = "case"
	EarUnknown = "unknown"
)

// Ear describes which pods are in the ear.
type Ear struct {
	Known bool `json:"known"`
	// Sided is false when we know how many pods are in the ear but not which.
	Sided  bool   `json:"sided"`
	Left   string `json:"left"`
	Right  string `json:"right"`
	Count  int    `json:"count"`
	Source string `json:"source"`
}

func unknownEar() Ear {
	return Ear{Left: EarUnknown, Right: EarUnknown}
}

// Controls are the settings stored on the AirPods (nil = not reported yet).
type Controls struct {
	ListeningMode         string   `json:"listeningMode,omitempty"`
	ListeningCycle        []string `json:"listeningCycle,omitempty"`
	ConversationAwareness *bool    `json:"conversationAwareness,omitempty"`
	PersonalizedVolume    *bool    `json:"personalizedVolume,omitempty"`
	OneBudANC             *bool    `json:"oneBudAnc,omitempty"`
	VolumeSwipe           *bool    `json:"volumeSwipe,omitempty"`
	EarDetection          *bool    `json:"earDetection,omitempty"`
	AllowOff              *bool    `json:"allowOff,omitempty"`
	AdaptiveStrength      *int     `json:"adaptiveStrength,omitempty"`
	PressSpeed            *int     `json:"pressSpeed,omitempty"`
	HoldDuration          *int     `json:"holdDuration,omitempty"`
	MicMode               *int     `json:"micMode,omitempty"`       // 0 auto, 1 right, 2 left
	ToneVolume            *int     `json:"toneVolume,omitempty"`    // 0..100
	SwipeDuration         *int     `json:"swipeDuration,omitempty"` // 0 default, 1 longer, 2 longest
	CaseSounds            *bool    `json:"caseSounds,omitempty"`
	HangUpOnce            *bool    `json:"hangUpOnce,omitempty"`     // a single press ends a call (and two mute)
	SleepDetection        *bool    `json:"sleepDetection,omitempty"` // pause media when falling asleep
	ChargeLimit           *bool    `json:"chargeLimit,omitempty"`    // optimized charge limit
	// EQ is the custom equalizer, set only once the AirPods report one
	// (newer firmware).
	EQ *aap.CustomEQ `json:"eq,omitempty"`
	// Hearing aid switches (AAP); its settings travel over ATT.
	HearingAid         *bool `json:"hearingAid,omitempty"`
	HearingAssist      *bool `json:"hearingAssist,omitempty"`
	AmplificationSwipe *bool `json:"amplificationSwipe,omitempty"`
}

// Adjustments are the sliders Apple shows for Transparency customization
// and the hearing aid, folded from the per-ear values the AirPods keep.
type Adjustments struct {
	Amplification     float64 `json:"amplification"`  // -1..1
	Balance           float64 `json:"balance"`        // -1 left .. 1 right
	Tone              float64 `json:"tone"`           // -1 darker .. 1 brighter
	NoiseReduction    float64 `json:"noiseReduction"` // 0..1
	ConversationBoost bool    `json:"conversationBoost"`
}

// TransparencyView is the Transparency customization (ATT).
type TransparencyView struct {
	Enabled bool `json:"enabled"`
	Adjustments
}

// HearingAidView is the hearing aid's audiogram and adjustments (ATT).
type HearingAidView struct {
	Adjustments
	OwnVoice float64 `json:"ownVoice"`
	// Left and Right are the hearing loss in dB HL at att.AudiogramHz.
	Left  [8]float64 `json:"left"`
	Right [8]float64 `json:"right"`
}

// Nearby is an Apple audio device seen via BLE.
type Nearby struct {
	Address string       `json:"address"`
	Model   models.Model `json:"model"`
	RSSI    int          `json:"rssi"`
	Left    BatteryPart  `json:"left"`
	Right   BatteryPart  `json:"right"`
	Case    BatteryPart  `json:"case"`
	Single  BatteryPart  `json:"single"`
	Seen    time.Time    `json:"seen"`
	Mine    bool         `json:"mine"`
}

// ClassicDevice is a Bluetooth Classic device known to the OS.
type ClassicDevice struct {
	Address   string `json:"address"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Paired    bool   `json:"paired"`
	Apple     bool   `json:"apple"`
	Audio     bool   `json:"audio"`
	ProductID uint16 `json:"productId"`
	Active    bool   `json:"active"`
}

// AudioState is the host output volume and balance.
type AudioState struct {
	Volume  float64 `json:"volume"`
	Balance float64 `json:"balance"`
}

// ShareState lists the audio outputs and which of them play together.
type ShareState struct {
	Outputs []platform.AudioOutput `json:"outputs"`
	Active  []string               `json:"active,omitempty"`
	// AirPods is the ID of the active AirPods' output, if the system has one.
	AirPods string `json:"airpods,omitempty"`
}

// GestureState describes a running head gesture session.
type GestureState struct {
	// Call is the caller of the ringing call ("" while trying gestures out).
	Call string `json:"call,omitempty"`
	Test bool   `json:"test"`
}

// PopupInfo is shown when AirPods appear nearby (case opened).
type PopupInfo struct {
	Name      string       `json:"name"`
	Model     models.Model `json:"model"`
	Left      BatteryPart  `json:"left"`
	Right     BatteryPart  `json:"right"`
	Case      BatteryPart  `json:"case"`
	Single    BatteryPart  `json:"single"`
	Connected bool         `json:"connected"`
	Mine      bool         `json:"mine"`
	At        time.Time    `json:"at"`
}

func ptr[T any](v T) *T { return &v }
