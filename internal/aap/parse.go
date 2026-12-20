package aap

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrShort is returned when a packet is too short for its opcode.
var ErrShort = errors.New("aap: packet too short")

// Packet is a decoded AAP packet.
type Packet struct {
	Opcode  Opcode
	Payload []byte
	Raw     []byte
}

// Decode splits a raw packet into opcode and payload. It returns false for
// packets that do not use the standard 04 00 04 00 header (for example the
// handshake acknowledgement).
func Decode(raw []byte) (Packet, bool) {
	if len(raw) < 6 || !bytes.Equal(raw[:4], header) {
		return Packet{Raw: raw}, false
	}
	return Packet{
		Opcode:  Opcode(binary.LittleEndian.Uint16(raw[4:6])),
		Payload: raw[6:],
		Raw:     raw,
	}, true
}

// Component identifies a battery in a battery notification.
type Component byte

const (
	ComponentSingle Component = 0x01
	ComponentRight  Component = 0x02
	ComponentLeft   Component = 0x04
	ComponentCase   Component = 0x08
)

func (c Component) String() string {
	switch c {
	case ComponentSingle:
		return "single"
	case ComponentRight:
		return "right"
	case ComponentLeft:
		return "left"
	case ComponentCase:
		return "case"
	}
	return "unknown"
}

// BatteryStatus is the charging state reported for a component.
type BatteryStatus byte

const (
	BatteryUnknown      BatteryStatus = 0x00
	BatteryCharging     BatteryStatus = 0x01
	BatteryDischarging  BatteryStatus = 0x02
	BatteryDisconnected BatteryStatus = 0x04
	BatteryOptimized    BatteryStatus = 0x05 // on the charger, held at a learned limit
)

// Charging reports whether the component is on the charger, including while
// optimized charging holds it below 100%.
func (s BatteryStatus) Charging() bool {
	return s == BatteryCharging || s == BatteryOptimized
}

// BatteryEntry is one component of a battery notification.
type BatteryEntry struct {
	Component Component     `json:"component"`
	Level     int           `json:"level"`
	Status    BatteryStatus `json:"status"`
}

// Available reports whether the component is connected and has a level.
func (b BatteryEntry) Available() bool {
	return b.Status != BatteryDisconnected && b.Level >= 0 && b.Level <= 100
}

// ParseBattery decodes the payload of an OpBattery packet:
//
//	count, then count x [component, 0x01, level, status, 0x01]
func ParseBattery(payload []byte) ([]BatteryEntry, error) {
	if len(payload) < 1 {
		return nil, ErrShort
	}
	n := int(payload[0])
	if len(payload) < 1+n*5 {
		return nil, ErrShort
	}
	out := make([]BatteryEntry, 0, n)
	for i := 0; i < n; i++ {
		e := payload[1+i*5 : 1+i*5+5]
		out = append(out, BatteryEntry{
			Component: Component(e[0]),
			Level:     int(e[2]),
			Status:    BatteryStatus(e[3]),
		})
	}
	return out, nil
}

// EarState is the position of one pod.
type EarState byte

const (
	InEar    EarState = 0x00
	OutOfEar EarState = 0x01
	InCase   EarState = 0x02
)

func (e EarState) String() string {
	switch e {
	case InEar:
		return "ear"
	case OutOfEar:
		return "out"
	case InCase:
		return "case"
	}
	return "unknown"
}

// ParseEarDetection decodes an OpEarDetection payload: [primary, secondary].
func ParseEarDetection(payload []byte) (primary, secondary EarState, err error) {
	if len(payload) < 2 {
		return 0, 0, ErrShort
	}
	return EarState(payload[0]), EarState(payload[1]), nil
}

// ControlValue is a decoded OpControl packet.
type ControlValue struct {
	ID   ControlID
	Data [4]byte
}

// Bool decodes a boolean setting (0x01 = on).
func (c ControlValue) Bool() bool { return c.Data[0] == On }

// HangUpOnce decodes CtlCallManagement; ok is false for layouts SyncPods
// does not know.
func (c ControlValue) HangUpOnce() (hangUp, ok bool) {
	switch c.Data[1] {
	case CallPressHangsUp:
		return true, true
	case CallPressMutes:
		return false, true
	}
	return false, false
}

// ParseControl decodes an OpControl payload: [id, v0, v1, v2, v3].
func ParseControl(payload []byte) (ControlValue, error) {
	if len(payload) < 2 {
		return ControlValue{}, ErrShort
	}
	cv := ControlValue{ID: ControlID(payload[0])}
	copy(cv.Data[:], payload[1:])
	return cv, nil
}

// DeviceInfo holds the metadata reported by OpDeviceInfo.
type DeviceInfo struct {
	Name         string   `json:"name,omitempty"`
	ModelNumber  string   `json:"modelNumber,omitempty"`
	Manufacturer string   `json:"manufacturer,omitempty"`
	Serial       string   `json:"serial,omitempty"`
	SerialLeft   string   `json:"serialLeft,omitempty"`
	SerialRight  string   `json:"serialRight,omitempty"`
	Firmware     string   `json:"firmware,omitempty"`
	FirmwareAlt  string   `json:"firmwareAlt,omitempty"`
	Hardware     string   `json:"hardware,omitempty"`
	Strings      []string `json:"strings,omitempty"`
}

var (
	reModelNumber = regexp.MustCompile(`^A\d{4}$`)
	reFirmware    = regexp.MustCompile(`^\d{1,2}[A-Z]\d{1,4}[a-z]?$`)
	reSerial      = regexp.MustCompile(`^[A-Z0-9]{10,16}$`)
	reHardware    = regexp.MustCompile(`^\d+\.\d+(\.\d+)*$`)
)

// ParseDeviceInfo decodes the NUL-separated strings of an OpDeviceInfo
// payload. The exact layout varies between firmware versions, so fields are
// classified by shape rather than by position (except the name, which comes
// first).
func ParseDeviceInfo(payload []byte) DeviceInfo {
	var info DeviceInfo
	for _, seg := range bytes.Split(payload, []byte{0}) {
		s := strings.TrimSpace(string(seg))
		if len(s) < 2 || !printable(s) {
			continue
		}
		info.Strings = append(info.Strings, s)
	}
	serials := 0
	for i, s := range info.Strings {
		switch {
		case i == 0 && !reModelNumber.MatchString(s):
			info.Name = s
		case info.ModelNumber == "" && reModelNumber.MatchString(s):
			info.ModelNumber = s
		case info.Manufacturer == "" && (strings.Contains(s, "Apple") || strings.Contains(s, "Beats")):
			info.Manufacturer = s
		case reFirmware.MatchString(s):
			if info.Firmware == "" {
				info.Firmware = s
			} else if info.FirmwareAlt == "" && s != info.Firmware {
				info.FirmwareAlt = s
			}
		case info.Hardware == "" && reHardware.MatchString(s):
			info.Hardware = s
		case reSerial.MatchString(s):
			switch serials {
			case 0:
				info.Serial = s
			case 1:
				info.SerialLeft = s
			case 2:
				info.SerialRight = s
			}
			serials++
		}
	}
	return info
}

func printable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// ParseConversation decodes an OpConversation payload. The last byte is the
// speech level: 1-2 the user started speaking, 3+ speech ended and the volume
// should gradually return, 8-9 back to normal.
func ParseConversation(payload []byte) (byte, error) {
	if len(payload) < 1 {
		return 0, ErrShort
	}
	return payload[len(payload)-1], nil
}

// ProximityKeys are the keys used by the BLE advertisements.
type ProximityKeys struct {
	IRK    []byte
	EncKey []byte
}

// ParseProximityKeys decodes an OpProximityKeysResp payload:
//
//	count, then count x [type, 0x00, length, 0x00, key...]
//
// Type 0x01 is the IRK, type 0x04 the encryption key.
func ParseProximityKeys(payload []byte) (ProximityKeys, error) {
	var k ProximityKeys
	if len(payload) < 1 {
		return k, ErrShort
	}
	n := int(payload[0])
	i := 1
	for j := 0; j < n; j++ {
		if i+4 > len(payload) {
			return k, ErrShort
		}
		typ, ln := payload[i], int(payload[i+2])
		i += 4
		if i+ln > len(payload) {
			return k, ErrShort
		}
		key := append([]byte(nil), payload[i:i+ln]...)
		i += ln
		switch typ {
		case 0x01:
			k.IRK = key
		case 0x04:
			k.EncKey = key
		}
	}
	return k, nil
}

// HeadTracking is one head orientation sample.
type HeadTracking struct {
	Orientation     [3]int16 `json:"orientation"`
	HorizontalAccel int16    `json:"horizontalAccel"`
	VerticalAccel   int16    `json:"verticalAccel"`
}

// ParseHeadTracking decodes a head tracking sample (raw packet including the
// header). After the opcode come 00 00 10 00, the message length (16-bit,
// little-endian) and a protobuf message: field 1 is a sequence number, field
// 7 a message whose field 3 holds the sample. The sample has three
// orientation values at 20, 22 and 24 and the side-to-side and up-and-down
// acceleration at 28 and 30 (signed 16-bit, little-endian). The sequence
// number grows from one byte to two, so fixed offsets in the packet do not
// work. Other 0x17 packets (acknowledgements, other streams) return false.
func ParseHeadTracking(raw []byte) (HeadTracking, bool) {
	if len(raw) < 12 || raw[6] != 0x00 || raw[7] != 0x00 || raw[8] != 0x10 || raw[9] != 0x00 {
		return HeadTracking{}, false
	}
	msg := raw[12:]
	if n := int(binary.LittleEndian.Uint16(raw[10:12])); n <= len(msg) {
		msg = msg[:n]
	}
	inner, ok := protoBytes(msg, 7)
	if !ok {
		return HeadTracking{}, false
	}
	sample, ok := protoBytes(inner, 3)
	if !ok || len(sample) < 32 {
		return HeadTracking{}, false
	}
	le := func(i int) int16 { return int16(binary.LittleEndian.Uint16(sample[i : i+2])) }
	return HeadTracking{
		Orientation:     [3]int16{le(20), le(22), le(24)},
		HorizontalAccel: le(28),
		VerticalAccel:   le(30),
	}, true
}

// protoBytes returns the first length-delimited field with this number in a
// protobuf message.
func protoBytes(msg []byte, field uint64) ([]byte, bool) {
	for len(msg) > 0 {
		key, n := binary.Uvarint(msg)
		if n <= 0 {
			return nil, false
		}
		msg = msg[n:]
		switch key & 7 {
		case 0: // varint
			if _, n = binary.Uvarint(msg); n <= 0 {
				return nil, false
			}
			msg = msg[n:]
		case 1: // 64-bit
			if len(msg) < 8 {
				return nil, false
			}
			msg = msg[8:]
		case 2: // length-delimited
			size, n := binary.Uvarint(msg)
			if n <= 0 || size > uint64(len(msg)-n) {
				return nil, false
			}
			value := msg[n : n+int(size)]
			if key>>3 == field {
				return value, true
			}
			msg = msg[n+int(size):]
		case 5: // 32-bit
			if len(msg) < 4 {
				return nil, false
			}
			msg = msg[4:]
		default:
			return nil, false
		}
	}
	return nil, false
}

// StemPress is a press reported by the AirPods when the host handles presses.
type StemPress struct {
	Type byte `json:"type"` // 0x05 single, 0x06 double, 0x07 triple, 0x08 long
	Bud  byte `json:"bud"`  // 0x01 left, 0x02 right
}

// ParseStemPress decodes an OpStemPress payload.
func ParseStemPress(payload []byte) (StemPress, error) {
	if len(payload) < 2 {
		return StemPress{}, ErrShort
	}
	return StemPress{Type: payload[0], Bud: payload[1]}, nil
}

// EQMax is the top of each custom equalizer band; EQFlat leaves it unchanged.
const (
	EQMax  = 100
	EQFlat = 50
)

// CustomEQ is the three-band equalizer of newer AirPods firmware. When On is
// false the AirPods play their own tuning and keep the bands for later.
type CustomEQ struct {
	On   bool `json:"on"`
	Low  int  `json:"low"`
	Mid  int  `json:"mid"`
	High int  `json:"high"`
}

// Valid reports whether every band is within 0..EQMax.
func (e CustomEQ) Valid() bool {
	in := func(v int) bool { return v >= 0 && v <= EQMax }
	return in(e.Low) && in(e.Mid) && in(e.High)
}

// ParseCustomEQ decodes an OpCustomEQ payload:
//
//	length (2 bytes LE, 5), 0x01, state (0x01 off, 0x02 on), low, mid, high
func ParseCustomEQ(payload []byte) (CustomEQ, error) {
	if len(payload) < 7 {
		return CustomEQ{}, ErrShort
	}
	state := payload[3]
	eq := CustomEQ{On: state == eqOn, Low: int(payload[4]), Mid: int(payload[5]), High: int(payload[6])}
	if (state != eqOn && state != eqOff) || !eq.Valid() {
		return CustomEQ{}, fmt.Errorf("aap: invalid equalizer % x", payload[:7])
	}
	return eq, nil
}
