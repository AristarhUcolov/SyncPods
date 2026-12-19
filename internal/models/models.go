// Package models contains the database of Apple and Beats audio devices that
// SyncPods knows about, keyed by their Bluetooth product ID.
//
// The product ID is the same value that appears in:
//   - the Device ID (DID) profile / BlueZ "Modalias" (bluetooth:v004Cp200E...),
//   - bytes 3..4 of the BLE "proximity pairing" advertisement, read little-endian.
package models

import (
	"fmt"
	"sort"
	"strings"
)

// AppleVendorID is Apple's Bluetooth SIG company identifier.
const AppleVendorID = 0x004C

// Caps describes what a device model supports in hardware.
type Caps struct {
	ANC                   bool `json:"anc"`
	Transparency          bool `json:"transparency"`
	Adaptive              bool `json:"adaptive"`
	ConversationAwareness bool `json:"conversationAwareness"`
	PersonalizedVolume    bool `json:"personalizedVolume"`
	LoudSoundReduction    bool `json:"loudSoundReduction"`
	EarDetection          bool `json:"earDetection"`
	Case                  bool `json:"case"`
	SingleBattery         bool `json:"singleBattery"`
	OneBudANC             bool `json:"oneBudAnc"`
	VolumeSwipe           bool `json:"volumeSwipe"`
	HeadTracking          bool `json:"headTracking"`
	PressControls         bool `json:"pressControls"`
	DoubleTap             bool `json:"doubleTap"`
	DigitalCrown          bool `json:"digitalCrown"`
	HeartRate             bool `json:"heartRate"`
	HearingHealth         bool `json:"hearingHealth"`
	// CaseSpeaker: the charging case has a speaker (Find My sounds and
	// charging chimes).
	CaseSpeaker bool `json:"caseSpeaker"`
	// SleepDetection: the AirPods can pause media when the wearer falls
	// asleep (2025 firmware).
	SleepDetection bool `json:"sleepDetection"`
}

// Model is one entry of the device database.
type Model struct {
	ProductID uint16 `json:"productId"`
	Name      string `json:"name"`
	// Family groups visually similar devices: airpods, airpods-pro,
	// airpods-max, beats-buds, beats-headphones.
	Family string `json:"family"`
	// Image is the key of the illustration used by the UI.
	Image string `json:"image"`
	Caps  Caps   `json:"caps"`
	// Verified is true when the product ID is confirmed by several
	// independent community sources or by real AirPods reporting it.
	// Unverified IDs may be wrong.
	Verified bool `json:"verified"`
	Known    bool `json:"known"`
}

var (
	capsAirPods12 = Caps{EarDetection: true, Case: true, DoubleTap: true}
	capsAirPods3  = Caps{EarDetection: true, Case: true, PressControls: true, HeadTracking: true}
	capsAirPods4  = func() Caps { c := capsAirPods3; c.SleepDetection = true; return c }()
	capsAirPods4A = Caps{ANC: true, Transparency: true, Adaptive: true, ConversationAwareness: true,
		PersonalizedVolume: true, LoudSoundReduction: true, EarDetection: true, Case: true,
		PressControls: true, HeadTracking: true, CaseSpeaker: true, SleepDetection: true}
	capsPro1 = Caps{ANC: true, Transparency: true, OneBudANC: true, EarDetection: true, Case: true,
		PressControls: true, HeadTracking: true}
	capsPro2 = Caps{ANC: true, Transparency: true, Adaptive: true, ConversationAwareness: true,
		PersonalizedVolume: true, LoudSoundReduction: true, OneBudANC: true, VolumeSwipe: true,
		EarDetection: true, Case: true, PressControls: true, HeadTracking: true, HearingHealth: true,
		CaseSpeaker: true, SleepDetection: true}
	capsPro3 = func() Caps { c := capsPro2; c.HeartRate = true; return c }()
	capsMax  = Caps{ANC: true, Transparency: true, SingleBattery: true, EarDetection: true,
		HeadTracking: true, DigitalCrown: true}
)

var database = []Model{
	{ProductID: 0x2002, Name: "AirPods", Family: "airpods", Image: "airpods", Caps: capsAirPods12, Verified: true},
	{ProductID: 0x200F, Name: "AirPods (2nd gen)", Family: "airpods", Image: "airpods", Caps: capsAirPods12, Verified: true},
	{ProductID: 0x2013, Name: "AirPods (3rd gen)", Family: "airpods", Image: "airpods3", Caps: capsAirPods3, Verified: true},
	{ProductID: 0x2019, Name: "AirPods 4", Family: "airpods", Image: "airpods3", Caps: capsAirPods4},
	{ProductID: 0x201B, Name: "AirPods 4 (ANC)", Family: "airpods", Image: "airpods3", Caps: capsAirPods4A, Verified: true}, // seen on real AirPods 4 with ANC
	{ProductID: 0x200E, Name: "AirPods Pro", Family: "airpods-pro", Image: "airpods-pro", Caps: capsPro1, Verified: true},
	{ProductID: 0x2014, Name: "AirPods Pro 2", Family: "airpods-pro", Image: "airpods-pro", Caps: capsPro2, Verified: true},
	{ProductID: 0x2024, Name: "AirPods Pro 2 (USB-C)", Family: "airpods-pro", Image: "airpods-pro", Caps: capsPro2, Verified: true},
	{ProductID: 0x2027, Name: "AirPods Pro 3", Family: "airpods-pro", Image: "airpods-pro", Caps: capsPro3},
	{ProductID: 0x200A, Name: "AirPods Max", Family: "airpods-max", Image: "airpods-max", Caps: capsMax, Verified: true},
	{ProductID: 0x201F, Name: "AirPods Max (USB-C)", Family: "airpods-max", Image: "airpods-max", Caps: capsMax},

	{ProductID: 0x2003, Name: "Powerbeats3", Family: "beats-buds", Image: "beats-buds", Caps: Caps{SingleBattery: true}, Verified: true},
	{ProductID: 0x2005, Name: "BeatsX", Family: "beats-buds", Image: "beats-buds", Caps: Caps{SingleBattery: true}, Verified: true},
	{ProductID: 0x2006, Name: "Beats Solo3", Family: "beats-headphones", Image: "beats-headphones", Caps: Caps{SingleBattery: true}, Verified: true},
	{ProductID: 0x2009, Name: "Beats Studio3", Family: "beats-headphones", Image: "beats-headphones", Caps: Caps{SingleBattery: true, ANC: true}, Verified: true},
	{ProductID: 0x200B, Name: "Powerbeats Pro", Family: "beats-buds", Image: "beats-buds", Caps: Caps{EarDetection: true, Case: true}, Verified: true},
	{ProductID: 0x200C, Name: "Beats Solo Pro", Family: "beats-headphones", Image: "beats-headphones", Caps: Caps{SingleBattery: true, ANC: true, Transparency: true}, Verified: true},
	{ProductID: 0x2010, Name: "Beats Flex", Family: "beats-buds", Image: "beats-buds", Caps: Caps{SingleBattery: true}, Verified: true},
	{ProductID: 0x2011, Name: "Beats Studio Buds", Family: "beats-buds", Image: "beats-buds", Caps: Caps{ANC: true, Transparency: true, Case: true}, Verified: true},
	{ProductID: 0x2012, Name: "Beats Fit Pro", Family: "beats-buds", Image: "beats-buds", Caps: Caps{ANC: true, Transparency: true, EarDetection: true, Case: true, HeadTracking: true}, Verified: true},
	{ProductID: 0x2016, Name: "Beats Studio Buds+", Family: "beats-buds", Image: "beats-buds", Caps: Caps{ANC: true, Transparency: true, Case: true}, Verified: true},
	{ProductID: 0x2017, Name: "Beats Studio Pro", Family: "beats-headphones", Image: "beats-headphones", Caps: Caps{SingleBattery: true, ANC: true, Transparency: true}},
	{ProductID: 0x201D, Name: "Powerbeats Pro 2", Family: "beats-buds", Image: "beats-buds", Caps: Caps{ANC: true, Transparency: true, EarDetection: true, Case: true, HeartRate: true}},
	{ProductID: 0x2025, Name: "Beats Solo 4", Family: "beats-headphones", Image: "beats-headphones", Caps: Caps{SingleBattery: true}},
	{ProductID: 0x2026, Name: "Beats Solo Buds", Family: "beats-buds", Image: "beats-buds", Caps: Caps{Case: true}},
}

var byID = func() map[uint16]Model {
	m := make(map[uint16]Model, len(database))
	for _, d := range database {
		d.Known = true
		m[d.ProductID] = d
	}
	return m
}()

// numbers maps the model numbers printed on each earbud (and reported over
// AAP, e.g. "A2084") to product IDs, after Apple's "Identify your AirPods"
// page and the LibrePods device list.
var numbers = map[string]uint16{
	"A1523": 0x2002, "A1722": 0x2002, // AirPods
	"A2032": 0x200F, "A2031": 0x200F, // AirPods (2nd gen)
	"A2565": 0x2013, "A2564": 0x2013, // AirPods (3rd gen)
	"A3053": 0x2019, "A3050": 0x2019, "A3054": 0x2019, // AirPods 4
	"A3056": 0x201B, "A3055": 0x201B, "A3057": 0x201B, // AirPods 4 (ANC)
	"A2084": 0x200E, "A2083": 0x200E, // AirPods Pro
	"A2931": 0x2014, "A2699": 0x2014, "A2698": 0x2014, // AirPods Pro 2
	"A3047": 0x2024, "A3048": 0x2024, "A3049": 0x2024, // AirPods Pro 2 (USB-C)
	"A3063": 0x2027, "A3064": 0x2027, "A3065": 0x2027, // AirPods Pro 3
	"A2096": 0x200A, // AirPods Max
	"A3184": 0x201F, // AirPods Max (USB-C)
}

// LookupNumber returns the model for a model number such as "A2084".
func LookupNumber(number string) (Model, bool) {
	id, ok := numbers[strings.ToUpper(strings.TrimSpace(number))]
	if !ok {
		return Model{}, false
	}
	return Lookup(id)
}

// Lookup returns the model for a product ID.
func Lookup(productID uint16) (Model, bool) {
	m, ok := byID[productID]
	return m, ok
}

// LookupOrUnknown returns the model for a product ID, or a conservative
// placeholder for an unknown Apple device.
func LookupOrUnknown(productID uint16) Model {
	if m, ok := byID[productID]; ok {
		return m
	}
	return Unknown(productID)
}

// Unknown returns a placeholder model with conservative capabilities.
func Unknown(productID uint16) Model {
	name := "AirPods"
	if productID != 0 {
		name = fmt.Sprintf("Apple audio device (0x%04X)", productID)
	}
	return Model{
		ProductID: productID,
		Name:      name,
		Family:    "airpods",
		Image:     "airpods-pro",
		Caps:      Caps{EarDetection: true, Case: true},
	}
}

// All returns every known model sorted by name (used by the "model override"
// picker in the UI).
func All() []Model {
	out := make([]Model, 0, len(byID))
	for _, m := range byID {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProductID < out[j].ProductID })
	return out
}

// GuessFromName guesses a model from a classic Bluetooth device name such as
// "Artur's AirPods Pro". It is only a fallback when neither the DID record nor
// the BLE advertisement is available, so it picks the most common generation.
func GuessFromName(name string) (Model, bool) {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "airpods max"):
		return byID[0x200A], true
	case strings.Contains(n, "airpods pro"):
		return byID[0x2014], true
	case strings.Contains(n, "airpods"):
		return byID[0x200F], true
	case strings.Contains(n, "powerbeats pro"):
		return byID[0x200B], true
	case strings.Contains(n, "beats fit pro"):
		return byID[0x2012], true
	case strings.Contains(n, "beats studio buds"):
		return byID[0x2011], true
	case strings.Contains(n, "beats"), strings.Contains(n, "powerbeats"):
		return Model{Name: name, Family: "beats-buds", Image: "beats-buds", Caps: Caps{SingleBattery: true}}, true
	}
	return Model{}, false
}

// LooksLikeAppleAudio reports whether a device name looks like AirPods/Beats.
func LooksLikeAppleAudio(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "airpods") || strings.Contains(n, "beats")
}

// ColorName maps the color byte of the proximity advertisement to a key.
func ColorName(b byte) string {
	switch b {
	case 0x00:
		return "white"
	case 0x01:
		return "black"
	case 0x02:
		return "red"
	case 0x03:
		return "blue"
	case 0x04:
		return "pink"
	case 0x05:
		return "gray"
	case 0x06:
		return "silver"
	case 0x07:
		return "gold"
	case 0x08:
		return "rose-gold"
	case 0x09:
		return "space-gray"
	case 0x0A:
		return "dark-blue"
	case 0x0B:
		return "light-blue"
	case 0x0C:
		return "yellow"
	}
	return ""
}
