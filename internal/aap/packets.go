// Package aap implements the Apple Accessory Protocol (AAP, also called AACP)
// spoken by AirPods over a Bluetooth Classic L2CAP channel on PSM 0x1001.
//
// This is the channel an iPhone uses to switch noise control modes, rename the
// AirPods, read exact battery levels, ear detection events, firmware versions
// and so on. The packet formats come from public community reverse engineering
// (LibrePods, formerly "AirPods Like Normal", and others). SyncPods implements
// them from scratch in Go.
//
// Every packet after the handshake starts with the header 04 00 04 00 followed
// by a little-endian 16-bit opcode and an opcode-specific payload.
package aap

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

// PSM is the L2CAP protocol/service multiplexer used by AAP.
const PSM = 0x1001

// ServiceUUID is advertised in the SDP records of AirPods; Linux (BlueZ) lists
// it in Device1.UUIDs, which lets us detect AAP-capable devices.
const ServiceUUID = "74ec2172-0bad-4d01-8f77-997b2be0722a"

// Opcode identifies the type of an AAP packet.
type Opcode uint16

const (
	OpBattery           Opcode = 0x0004
	OpEarDetection      Opcode = 0x0006
	OpControl           Opcode = 0x0009
	OpNotifications     Opcode = 0x000F
	OpHeadTracking      Opcode = 0x0017
	OpStemPress         Opcode = 0x0019
	OpRename            Opcode = 0x001A
	OpDeviceInfo        Opcode = 0x001D
	OpProximityKeysReq  Opcode = 0x0030
	OpProximityKeysResp Opcode = 0x0031
	OpConversation      Opcode = 0x004B
	OpSetFeatures       Opcode = 0x004D
	OpCustomEQ          Opcode = 0x0063 // three-band equalizer (newer firmware)
)

func (o Opcode) String() string {
	switch o {
	case OpBattery:
		return "battery"
	case OpEarDetection:
		return "ear-detection"
	case OpControl:
		return "control"
	case OpNotifications:
		return "notifications"
	case OpHeadTracking:
		return "head-tracking"
	case OpStemPress:
		return "stem-press"
	case OpRename:
		return "rename"
	case OpDeviceInfo:
		return "device-info"
	case OpProximityKeysReq:
		return "proximity-keys-request"
	case OpProximityKeysResp:
		return "proximity-keys"
	case OpConversation:
		return "conversation-awareness"
	case OpSetFeatures:
		return "set-features"
	case OpCustomEQ:
		return "custom-eq"
	}
	return fmt.Sprintf("op-%#04x", uint16(o))
}

// ControlID identifies a setting changed or reported with OpControl packets.
type ControlID byte

// Control identifiers. The ones marked "community-verified" are used by
// several open-source clients; the others are documented by the community
// but less widely tested and are exposed as experimental in the UI.
const (
	CtlMicMode               ControlID = 0x01 // 0 auto, 1 always right, 2 always left
	CtlEarDetection          ControlID = 0x0A // automatic ear detection on the AirPods
	CtlListeningMode         ControlID = 0x0D // community-verified
	CtlPressSpeed            ControlID = 0x17 // double-click interval: 0 default, 1 slower, 2 slowest
	CtlPressHoldDuration     ControlID = 0x18 // 0 default, 1 shorter, 2 shortest
	CtlListeningModeCycle    ControlID = 0x1A // community-verified, bitmask of modes
	CtlOneBudANC             ControlID = 0x1B // noise cancellation with one AirPod
	CtlChimeVolume           ControlID = 0x1F // tone volume: 0..100
	CtlVolumeSwipeInterval   ControlID = 0x23 // swipe duration: 0 default, 1 longer, 2 longest
	CtlCallManagement        ControlID = 0x24 // [0x00, CallPress...]: what one press does in a call
	CtlVolumeSwipe           ControlID = 0x25
	CtlPersonalizedVolume    ControlID = 0x26 // adaptive volume
	CtlConversationAwareness ControlID = 0x28 // community-verified
	CtlHearingAid            ControlID = 0x2C // [enrolled, enabled], each On/Off
	CtlAdaptiveStrength      ControlID = 0x2E // Adaptive Audio's noise cancellation: 0 (lets the most noise in) .. 100 (the least)
	CtlAmplificationSwipe    ControlID = 0x2F // swipe to change the hearing aid's amplification
	CtlInCaseTone            ControlID = 0x31 // charging case sounds
	CtlHearingAssist         ControlID = 0x33 // turned on and off with the hearing aid
	CtlAllowOffOption        ControlID = 0x34
	CtlSleepDetection        ControlID = 0x35 // pause media when the wearer falls asleep
	CtlDynamicEndOfCharge    ControlID = 0x3B // optimized charge limit
)

func (c ControlID) String() string {
	switch c {
	case CtlMicMode:
		return "mic-mode"
	case CtlEarDetection:
		return "ear-detection"
	case CtlListeningMode:
		return "listening-mode"
	case CtlPressSpeed:
		return "press-speed"
	case CtlPressHoldDuration:
		return "press-hold-duration"
	case CtlListeningModeCycle:
		return "listening-mode-cycle"
	case CtlOneBudANC:
		return "one-bud-anc"
	case CtlChimeVolume:
		return "chime-volume"
	case CtlVolumeSwipeInterval:
		return "volume-swipe-interval"
	case CtlCallManagement:
		return "call-management"
	case CtlVolumeSwipe:
		return "volume-swipe"
	case CtlPersonalizedVolume:
		return "personalized-volume"
	case CtlConversationAwareness:
		return "conversation-awareness"
	case CtlHearingAid:
		return "hearing-aid"
	case CtlAmplificationSwipe:
		return "amplification-swipe"
	case CtlHearingAssist:
		return "hearing-assist"
	case CtlAdaptiveStrength:
		return "adaptive-strength"
	case CtlInCaseTone:
		return "in-case-tone"
	case CtlAllowOffOption:
		return "allow-off-option"
	case CtlSleepDetection:
		return "sleep-detection"
	case CtlDynamicEndOfCharge:
		return "dynamic-end-of-charge"
	}
	return fmt.Sprintf("control-%#02x", byte(c))
}

// Boolean settings are encoded as 0x01 = on, 0x02 = off.
const (
	On  byte = 0x01
	Off byte = 0x02
)

// BoolByte encodes a boolean setting.
func BoolByte(v bool) byte {
	if v {
		return On
	}
	return Off
}

// ListeningMode is the noise control mode.
type ListeningMode byte

const (
	ModeOff          ListeningMode = 0x01
	ModeANC          ListeningMode = 0x02
	ModeTransparency ListeningMode = 0x03
	ModeAdaptive     ListeningMode = 0x04
)

// AllModes lists the listening modes in UI order.
var AllModes = []ListeningMode{ModeOff, ModeTransparency, ModeAdaptive, ModeANC}

func (m ListeningMode) String() string {
	switch m {
	case ModeOff:
		return "off"
	case ModeANC:
		return "anc"
	case ModeTransparency:
		return "transparency"
	case ModeAdaptive:
		return "adaptive"
	}
	return ""
}

// ParseListeningMode converts "off", "anc", "transparency" or "adaptive".
func ParseListeningMode(s string) (ListeningMode, bool) {
	for _, m := range AllModes {
		if m.String() == s {
			return m, true
		}
	}
	return 0, false
}

// bit returns the bit used for the mode in the listening mode cycle mask.
func (m ListeningMode) bit() byte {
	if m < ModeOff || m > ModeAdaptive {
		return 0
	}
	return 1 << (byte(m) - 1)
}

// ModesFromMask decodes a listening mode cycle bitmask.
func ModesFromMask(mask byte) []ListeningMode {
	var out []ListeningMode
	for _, m := range AllModes {
		if mask&m.bit() != 0 {
			out = append(out, m)
		}
	}
	return out
}

// MaskFromModes encodes a listening mode cycle bitmask.
func MaskFromModes(modes []ListeningMode) byte {
	var mask byte
	for _, m := range modes {
		mask |= m.bit()
	}
	return mask
}

var header = []byte{0x04, 0x00, 0x04, 0x00}

// packet builds header + opcode + payload.
func packet(op Opcode, payload ...byte) []byte {
	b := make([]byte, 0, 6+len(payload))
	b = append(b, header...)
	b = append(b, byte(op), byte(op>>8))
	return append(b, payload...)
}

// Handshake must be the first packet sent after the L2CAP channel opens.
func Handshake() []byte {
	return []byte{0x00, 0x00, 0x04, 0x00, 0x01, 0x00, 0x02, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
}

// DefaultFeatureFlags enables the optional features (conversation awareness
// events, adaptive transparency) that an iPhone normally unlocks.
const DefaultFeatureFlags = 0xFF

// SetFeatures tells the AirPods which host-side features are supported.
func SetFeatures(flags byte) []byte {
	return packet(OpSetFeatures, flags, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00)
}

// RequestNotifications subscribes to battery, ear detection, settings and
// other notifications.
func RequestNotifications() []byte {
	return packet(OpNotifications, 0xFF, 0xFF, 0xFF, 0xFF)
}

// RequestProximityKeys asks for the IRK and encryption key used by the BLE
// advertisements.
func RequestProximityKeys() []byte {
	return packet(OpProximityKeysReq, 0x05, 0x00)
}

// Control builds a settings packet. Values are padded to four bytes.
func Control(id ControlID, values ...byte) []byte {
	v := [4]byte{}
	copy(v[:], values)
	return packet(OpControl, byte(id), v[0], v[1], v[2], v[3])
}

// ControlBool builds a boolean settings packet.
func ControlBool(id ControlID, on bool) []byte {
	return Control(id, BoolByte(on))
}

// Call management layouts: the second byte of CtlCallManagement. Answering
// a call is always a single press.
const (
	CallPressMutes   byte = 0x03 // press once to mute, twice to hang up (default)
	CallPressHangsUp byte = 0x02 // press once to hang up, twice to mute
)

// SetCallManagement chooses whether a single press during a call hangs up
// (and a double press mutes) or the other way round.
func SetCallManagement(hangUpOnce bool) []byte {
	v := CallPressMutes
	if hangUpOnce {
		v = CallPressHangsUp
	}
	return Control(CtlCallManagement, 0x00, v)
}

// SetHearingAid turns the hearing aid on or off: CtlHearingAid (marking the
// AirPods enrolled, as there's no Apple hearing test here) followed by
// CtlHearingAssist.
func SetHearingAid(on bool) [][]byte {
	return [][]byte{Control(CtlHearingAid, On, BoolByte(on)), ControlBool(CtlHearingAssist, on)}
}

// Custom equalizer states, as carried by OpCustomEQ.
const (
	eqOff byte = 0x01 // the AirPods' own tuning
	eqOn  byte = 0x02 // the custom curve
)

// SetCustomEQ sends the three-band equalizer. Bands run 0..100, 50 is flat.
func SetCustomEQ(eq CustomEQ) ([]byte, error) {
	if !eq.Valid() {
		return nil, fmt.Errorf("aap: equalizer bands must be 0..%d", EQMax)
	}
	state := eqOff
	if eq.On {
		state = eqOn
	}
	return packet(OpCustomEQ, 0x05, 0x00, 0x01, state, byte(eq.Low), byte(eq.Mid), byte(eq.High)), nil
}

// SetListeningMode switches the noise control mode.
func SetListeningMode(m ListeningMode) []byte {
	return Control(CtlListeningMode, byte(m))
}

// SetListeningModeCycle selects which modes "press and hold" cycles through.
func SetListeningModeCycle(modes []ListeningMode) []byte {
	return Control(CtlListeningModeCycle, MaskFromModes(modes))
}

// MaxNameLength is the longest name (in bytes) accepted by Rename.
const MaxNameLength = 32

// Rename changes the name the AirPods report to every device.
func Rename(name string) ([]byte, error) {
	if name == "" || len(name) > MaxNameLength || !utf8.ValidString(name) {
		return nil, fmt.Errorf("aap: name must be 1..%d bytes of UTF-8", MaxNameLength)
	}
	payload := append([]byte{0x01, byte(len(name)), 0x00}, name...)
	return packet(OpRename, payload...), nil
}

// StartHeadTracking asks the AirPods to stream head orientation samples
// (stream 16, one sample every 40 ms). Current firmware, AirPods 4 among it,
// answers only this request.
func StartHeadTracking() []byte {
	return packet(OpHeadTracking, 0x00, 0x00, 0x10, 0x00, 0x0F, 0x00, 0x08, 0x73, 0x42, 0x0B, 0x08, 0x10,
		0x10, 0x02, 0x1A, 0x05, 0x01, 0x40, 0x9C, 0x00, 0x00)
}

// StopHeadTracking stops the stream StartHeadTracking started.
func StopHeadTracking() []byte {
	return packet(OpHeadTracking, 0x00, 0x00, 0x10, 0x00, 0x0F, 0x00, 0x08, 0x75, 0x42, 0x0B, 0x08, 0x10,
		0x10, 0x02, 0x1A, 0x05, 0x01, 0x00, 0x00, 0x00, 0x00)
}

// StartHeadTrackingLegacy is the older request (stream 14), for firmware
// that does not answer StartHeadTracking.
func StartHeadTrackingLegacy() []byte {
	return packet(OpHeadTracking, 0x00, 0x00, 0x10, 0x00, 0x10, 0x00, 0x08, 0xA1, 0x02, 0x42, 0x0B, 0x08,
		0x0E, 0x10, 0x02, 0x1A, 0x05, 0x01, 0x40, 0x9C, 0x00, 0x00)
}

// StopHeadTrackingLegacy stops the stream StartHeadTrackingLegacy started.
func StopHeadTrackingLegacy() []byte {
	return packet(OpHeadTracking, 0x00, 0x00, 0x10, 0x00, 0x11, 0x00, 0x08, 0x7E, 0x10, 0x02, 0x42, 0x0B,
		0x08, 0x4E, 0x10, 0x02, 0x1A, 0x05, 0x01, 0x00, 0x00, 0x00, 0x00)
}

// HeadTrackingPacket builds a sample packet the way the AirPods send it,
// for the demo and tests (see ParseHeadTracking).
func HeadTrackingPacket(seq uint32, s HeadTracking) []byte {
	sample := make([]byte, 58)
	sample[0] = 0x01
	put := func(at int, v int16) { binary.LittleEndian.PutUint16(sample[at:], uint16(v)) }
	put(20, s.Orientation[0])
	put(22, s.Orientation[1])
	put(24, s.Orientation[2])
	put(28, s.HorizontalAccel)
	put(30, s.VerticalAccel)
	inner := append([]byte{0x08, 0x10, 0x1A, byte(len(sample))}, sample...)
	msg := binary.AppendUvarint([]byte{0x08}, uint64(seq))
	msg = append(msg, 0x10, 0x03, 0x3A, byte(len(inner)))
	msg = append(msg, inner...)
	p := packet(OpHeadTracking, 0x00, 0x00, 0x10, 0x00, byte(len(msg)), byte(len(msg)>>8))
	return append(p, msg...)
}
