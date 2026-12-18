package att

import (
	"encoding/binary"
	"errors"
	"math"
)

// ErrLayout is returned for values shorter than their known layout.
var ErrLayout = errors.New("att: unexpected value layout")

// AudiogramHz are the frequencies of the eight bands of the hearing aid:
// there, Ear.EQ holds the hearing loss at each one in dB HL.
var AudiogramHz = [8]int{250, 500, 1000, 2000, 3000, 4000, 6000, 8000}

// MaxHearingLoss is the largest hearing loss (dB HL) SyncPods sends.
const MaxHearingLoss = 120

// Ear is one ear's part of the Transparency and hearing aid values: twelve
// little-endian floats.
type Ear struct {
	EQ                [8]float32 `json:"eq"`
	Amplification     float32    `json:"amplification"`     // -1..1
	Tone              float32    `json:"tone"`              // -1 darker .. 1 brighter
	ConversationBoost bool       `json:"conversationBoost"` // 1.0 / 0.0
	NoiseReduction    float32    `json:"noiseReduction"`    // 0..1
}

// Layout shared by both values: a 4-byte head, the left ear, the right ear
// and, on newer firmware, the own-voice amplification.
const (
	offLeft     = 4
	offRight    = 52
	offOwnVoice = 100
	sizeBase    = 100
	sizeVoice   = 104
)

// Transparency is the Transparency customization value: whether it's on
// (the head, as 1.0 or 0.0), both ears and, on newer firmware, own-voice
// amplification.
type Transparency struct {
	Enabled  bool
	Left     Ear
	Right    Ear
	OwnVoice *float32
}

// ParseTransparency decodes the value of HandleTransparency.
func ParseTransparency(b []byte) (Transparency, error) {
	if len(b) < sizeBase {
		return Transparency{}, ErrLayout
	}
	t := Transparency{Enabled: getF(b, 0) > 0.5, Left: getEar(b, offLeft), Right: getEar(b, offRight)}
	if len(b) >= sizeVoice {
		v := getF(b, offOwnVoice)
		t.OwnVoice = &v
	}
	return t, nil
}

// Encode returns the value to write to HandleTransparency.
func (t Transparency) Encode() []byte {
	n := sizeBase
	if t.OwnVoice != nil {
		n = sizeVoice
	}
	b := make([]byte, n)
	putF(b, 0, flag(t.Enabled))
	putEar(b, offLeft, t.Left)
	putEar(b, offRight, t.Right)
	if t.OwnVoice != nil {
		putF(b, offOwnVoice, *t.OwnVoice)
	}
	return b
}

// HearingAid is the hearing aid value: a 4-byte header, both ears (EQ is
// the audiogram) and the own-voice amplification. The header and anything
// after the known fields are written back as read.
type HearingAid struct {
	Left     Ear
	Right    Ear
	OwnVoice float32
	raw      []byte
}

// ParseHearingAid decodes the value of HandleHearingAid.
func ParseHearingAid(b []byte) (HearingAid, error) {
	if len(b) < sizeVoice {
		return HearingAid{}, ErrLayout
	}
	return HearingAid{Left: getEar(b, offLeft), Right: getEar(b, offRight), OwnVoice: getF(b, offOwnVoice),
		raw: append([]byte(nil), b...)}, nil
}

// Encode returns the value to write to HandleHearingAid. Like the iPhone
// (as LibrePods observed), writes carry 0x64 in the third header byte.
func (h HearingAid) Encode() []byte {
	b := append([]byte(nil), h.raw...)
	if len(b) < sizeVoice {
		b = append(b, make([]byte, sizeVoice-len(b))...)
		b[0], b[1] = 0x02, 0x02
	}
	b[2] = 0x64
	putEar(b, offLeft, h.Left)
	putEar(b, offRight, h.Right)
	putF(b, offOwnVoice, h.OwnVoice)
	return b
}

// ParseLoudSoundReduction decodes HandleLoudSoundReduction: 0x01 is on.
func ParseLoudSoundReduction(b []byte) (bool, error) {
	if len(b) < 1 {
		return false, ErrLayout
	}
	return b[0] == 0x01, nil
}

// EncodeLoudSoundReduction returns the value that turns it on or off.
func EncodeLoudSoundReduction(on bool) []byte {
	if on {
		return []byte{0x01}
	}
	return []byte{0x00}
}

func getEar(b []byte, off int) Ear {
	var e Ear
	for i := range e.EQ {
		e.EQ[i] = getF(b, off+4*i)
	}
	e.Amplification = getF(b, off+32)
	e.Tone = getF(b, off+36)
	e.ConversationBoost = getF(b, off+40) > 0.5
	e.NoiseReduction = getF(b, off+44)
	return e
}

func putEar(b []byte, off int, e Ear) {
	for i, v := range e.EQ {
		putF(b, off+4*i, v)
	}
	putF(b, off+32, e.Amplification)
	putF(b, off+36, e.Tone)
	putF(b, off+40, flag(e.ConversationBoost))
	putF(b, off+44, e.NoiseReduction)
}

// getF reads a float; NaN and infinities (never valid here) read as 0.
func getF(b []byte, off int) float32 {
	v := math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	return v
}

func putF(b []byte, off int, v float32) {
	binary.LittleEndian.PutUint32(b[off:], math.Float32bits(v))
}

func flag(on bool) float32 {
	if on {
		return 1
	}
	return 0
}
