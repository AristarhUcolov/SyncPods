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
}

// BatteryPart is the battery of one component.
type BatteryPart struct {
	Level     int  `json:"level"`
	Charging  bool `json:"charging"`
	Available bool `json:"available"`
}

// Battery holds all battery levels of a device.
type Battery struct {
	Left    BatteryPart `json:"left"`
	Right   BatteryPart `json:"right"`
	Case    BatteryPart `json:"case"`
	Single  BatteryPart `json:"single"`
	Source  string      `json:"source"` // aap | ble | ""
	Updated time.Time   `json:"updated"`
}

func unknownBattery() Battery {
	u := BatteryPart{Level: -1}
	return Battery{Left: u, Right: u, Case: u, Single: u}
}

func partFromPod(p ble.Pod) BatteryPart {
	return BatteryPart{Level: p.Battery, Charging: p.Charging, Available: p.Battery >= 0}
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
