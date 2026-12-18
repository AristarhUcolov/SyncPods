// Package ble parses the Bluetooth Low Energy advertisements that AirPods and
// Beats headphones broadcast (Apple "Continuity" proximity pairing messages).
//
// These advertisements are readable by any operating system without pairing
// or special permissions, which is what makes battery levels, charging status
// and ear detection available on Windows, Linux and Android.
//
// Layout of the proximity pairing message (offsets inside the TLV):
//
//	0      type (0x07)
//	1      length (usually 0x19)
//	2      prefix: 0x01 when the device is paired
//	3..4   product ID, little-endian (0x0E 0x20 -> 0x200E = AirPods Pro)
//	5      status flags (in-ear bits, which pod is broadcasting, ...)
//	6      battery: low nibble = broadcasting pod, high nibble = other pod
//	7      low nibble = case battery, high nibble = charging flags
//	8      lid flags / open counter
//	9      color
//	10     connection state
//	11..26 encrypted payload
package ble

import (
	"errors"
)

// AppleCompanyID is Apple's Bluetooth SIG company identifier, used as the
// manufacturer-specific data key in advertisements.
const AppleCompanyID = 0x004C

// TypeProximityPairing is the Continuity message type broadcast by
// AirPods/Beats.
const TypeProximityPairing = 0x07

// ErrNotProximity is returned when the data has no proximity pairing message.
var ErrNotProximity = errors.New("ble: no proximity pairing message")

// Pod is the state of one earbud (or the case, or headphones).
type Pod struct {
	// Battery is 0..100 in steps of 10, or -1 when unknown.
	Battery  int  `json:"battery"`
	Charging bool `json:"charging"`
	InEar    bool `json:"inEar"`
}

// Known reports whether the battery level is known.
func (p Pod) Known() bool { return p.Battery >= 0 }

// Proximity is a decoded proximity pairing message.
type Proximity struct {
	ProductID uint16 `json:"productId"`
	Paired    bool   `json:"paired"`
	Status    byte   `json:"status"`

	Left  Pod `json:"left"`
	Right Pod `json:"right"`
	Case  Pod `json:"case"`
	// Current is the pod that sent this advertisement. For headphones with a
	// single battery (AirPods Max, Beats Solo...) this is the battery.
	Current Pod `json:"current"`

	// PrimaryLeft is true when the broadcasting pod is the left one.
	PrimaryLeft bool `json:"primaryLeft"`
	// ThisInCase is true when the broadcasting pod sits in the case.
	ThisInCase bool `json:"thisInCase"`
	// BothInCase is true when both pods are in the case.
	BothInCase bool `json:"bothInCase"`

	HasLid     bool `json:"hasLid"`
	LidOpen    bool `json:"lidOpen"`
	LidCounter byte `json:"lidCounter"`

	HasColor bool `json:"hasColor"`
	Color    byte `json:"color"`

	ConnState byte   `json:"connState"`
	Encrypted []byte `json:"-"`
}

// InEarCount returns how many pods are in the ear.
func (p *Proximity) InEarCount() int {
	n := 0
	if p.Left.InEar {
		n++
	}
	if p.Right.InEar {
		n++
	}
	return n
}

// ParseManufacturerData looks for a proximity pairing message in Apple
// manufacturer data (the bytes after the 0x004C company ID). Apple packs
// several Continuity messages as type/length/value records, so all records
// are scanned.
func ParseManufacturerData(data []byte) (*Proximity, error) {
	for i := 0; i+2 <= len(data); {
		typ, ln := data[i], int(data[i+1])
		end := i + 2 + ln
		if end > len(data) {
			// Some stacks truncate the last record; accept a proximity message
			// when it still carries the fields we need.
			end = len(data)
		}
		if typ == TypeProximityPairing {
			return parseProximity(data[i:end])
		}
		if ln == 0 {
			i += 2
			continue
		}
		i += 2 + ln
	}
	return nil, ErrNotProximity
}

// parseProximity decodes one proximity TLV (starting with the 0x07 type byte).
func parseProximity(b []byte) (*Proximity, error) {
	// We need at least type, length, prefix, product ID, status, battery and
	// case byte.
	if len(b) < 8 || b[0] != TypeProximityPairing {
		return nil, ErrNotProximity
	}
	p := &Proximity{
		Paired:    b[2] == 0x01,
		ProductID: uint16(b[3]) | uint16(b[4])<<8,
		Status:    b[5],
	}

	status := b[5]
	p.PrimaryLeft = status&0x20 != 0
	p.ThisInCase = status&0x40 != 0
	p.BothInCase = status&0x04 != 0

	curInEar := status&0x02 != 0
	otherInEar := status&0x08 != 0

	curBattery := nibbleToPercent(b[6] & 0x0F)
	otherBattery := nibbleToPercent(b[6] >> 4)

	caseBattery := nibbleToPercent(b[7] & 0x0F)
	flags := b[7] >> 4
	curCharging := flags&0x01 != 0
	otherCharging := flags&0x02 != 0
	caseCharging := flags&0x04 != 0

	cur := Pod{Battery: curBattery, Charging: curCharging, InEar: curInEar}
	other := Pod{Battery: otherBattery, Charging: otherCharging, InEar: otherInEar}
	p.Current = cur
	if p.PrimaryLeft {
		p.Left, p.Right = cur, other
	} else {
		p.Left, p.Right = other, cur
	}
	p.Case = Pod{Battery: caseBattery, Charging: caseCharging}

	if len(b) > 8 {
		p.HasLid = true
		p.LidCounter = b[8] & 0x07
		p.LidOpen = b[8]&0x08 == 0
	}
	if len(b) > 9 {
		p.HasColor = true
		p.Color = b[9]
	}
	if len(b) > 10 {
		p.ConnState = b[10]
	}
	if len(b) >= 27 {
		p.Encrypted = append([]byte(nil), b[11:27]...)
	}
	return p, nil
}

// nibbleToPercent converts a 0..10 battery nibble to percent. 0xF (and other
// out-of-range values) mean "unknown / not connected".
func nibbleToPercent(n byte) int {
	if n <= 10 {
		return int(n) * 10
	}
	return -1
}
