package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
)

// Settings are the user preferences, stored as JSON in the config directory.
type Settings struct {
	Language        string `json:"language"` // auto | en | ru
	Theme           string `json:"theme"`    // auto | light | dark
	AutoPause       bool   `json:"autoPause"`
	AutoResume      bool   `json:"autoResume"`
	PauseOnOne      bool   `json:"pauseOnOne"`
	LowBattery      bool   `json:"lowBattery"`
	LowBatteryLevel int    `json:"lowBatteryLevel"`
	ConnectNotify   bool   `json:"connectNotify"`
	Popup           bool   `json:"popup"`
	BLEScan         bool   `json:"bleScan"`
	RSSIThreshold   int    `json:"rssiThreshold"`
	CADucking       bool   `json:"caDucking"`
	CADuckLevel     int    `json:"caDuckLevel"`
	StartMinimized  bool   `json:"startMinimized"`
	ModelOverride   int    `json:"modelOverride"`
	PreferredDevice string `json:"preferredDevice"`
	Experimental    bool   `json:"experimental"`
	FeatureFlags    int    `json:"featureFlags"`
	// AnnounceMessages and AnnounceCalls read messages and callers aloud
	// while the AirPods are worn.
	AnnounceMessages bool `json:"announceMessages"`
	AnnounceCalls    bool `json:"announceCalls"`
	// HeadGestures: nod to answer a call, shake your head to decline it.
	HeadGestures bool `json:"headGestures"`
	// LastDevice remembers the most recent AirPods ("last seen").
	LastDevice *LastDevice `json:"lastDevice,omitempty"`
}

// LastDevice is the last AirPods SyncPods worked with.
type LastDevice struct {
	Address   string `json:"address"`
	Name      string `json:"name"`
	ProductID uint16 `json:"productId"`
	// ModelSource tells where ProductID came from (see Device.ModelSource).
	// Only a model the AirPods reported is used again at the next start.
	ModelSource string    `json:"modelSource,omitempty"`
	Seen        time.Time `json:"seen"`
	Battery     *Battery  `json:"battery,omitempty"`
	// IRK lets SyncPods recognise these AirPods' rotating BLE addresses
	// before the control channel is connected (hex encoded).
	IRK string `json:"irk,omitempty"`
	// EncKey decrypts the exact battery levels in their broadcasts (hex).
	EncKey string `json:"encKey,omitempty"`
}

// DefaultSettings returns the defaults.
func DefaultSettings() Settings {
	return Settings{
		Language:        "auto",
		Theme:           "auto",
		AutoPause:       true,
		AutoResume:      true,
		PauseOnOne:      true,
		LowBattery:      true,
		LowBatteryLevel: 20,
		ConnectNotify:   false,
		Popup:           true,
		BLEScan:         true,
		RSSIThreshold:   -70,
		CADucking:       true,
		CADuckLevel:     30,
		StartMinimized:  false,
		FeatureFlags:    aap.DefaultFeatureFlags,
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *Settings) normalize() {
	switch s.Language {
	case "auto", "en", "ru":
	default:
		s.Language = "auto"
	}
	switch s.Theme {
	case "auto", "light", "dark":
	default:
		s.Theme = "auto"
	}
	s.LowBatteryLevel = clamp(s.LowBatteryLevel, 5, 50)
	s.RSSIThreshold = clamp(s.RSSIThreshold, -100, -30)
	s.CADuckLevel = clamp(s.CADuckLevel, 5, 90)
	s.FeatureFlags = clamp(s.FeatureFlags, 0, 255)
	s.ModelOverride = clamp(s.ModelOverride, 0, 0xFFFF)
}

// SettingsStore loads and saves settings.
type SettingsStore struct {
	path string
	mu   sync.Mutex
	s    Settings
}

// NewSettingsStore loads settings from dir (defaults when missing). An empty
// dir keeps settings in memory only.
func NewSettingsStore(dir string) *SettingsStore {
	st := &SettingsStore{s: DefaultSettings()}
	if dir == "" {
		return st
	}
	st.path = filepath.Join(dir, "settings.json")
	if b, err := os.ReadFile(st.path); err == nil {
		s := DefaultSettings()
		if json.Unmarshal(b, &s) == nil {
			s.normalize()
			st.s = s
		}
	}
	return st
}

// Dir returns the settings folder ("" when settings live in memory only).
func (st *SettingsStore) Dir() string {
	if st.path == "" {
		return ""
	}
	return filepath.Dir(st.path)
}

// Get returns a copy of the settings.
func (st *SettingsStore) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	if s.LastDevice != nil {
		ld := *s.LastDevice
		s.LastDevice = &ld
	}
	return s
}

// Patch applies a partial JSON update and saves.
func (st *SettingsStore) Patch(patch []byte) (Settings, error) {
	st.mu.Lock()
	s := st.s
	if err := json.Unmarshal(patch, &s); err != nil {
		st.mu.Unlock()
		return st.Get(), err
	}
	s.normalize()
	st.s = s
	st.mu.Unlock()
	return st.Get(), st.save()
}

// Update modifies the settings with fn and saves.
func (st *SettingsStore) Update(fn func(*Settings)) error {
	st.mu.Lock()
	fn(&st.s)
	st.s.normalize()
	st.mu.Unlock()
	return st.save()
}

func (st *SettingsStore) save() error {
	if st.path == "" {
		return nil
	}
	st.mu.Lock()
	b, err := json.MarshalIndent(st.s, "", "  ")
	st.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

// ConfigDir returns the per-user configuration directory for SyncPods.
func ConfigDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	name := "syncpods"
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		name = "SyncPods"
	}
	return filepath.Join(base, name)
}
