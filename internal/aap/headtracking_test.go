package aap

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A sample from AirPods 4 (ANC), sequence number 0x4F; its last eight bytes
// were not recorded and are zero here.
const capturedSample = "04 00 04 00 17 00 00 00 10 00 44 00 08 4F 10 03 3A 3E 08 10 1A 3A" +
	" 01 D0 AC EF 4E 11 01 00 00 03 04 83 19 C3 42 7F 00 00 00 00 31 A5 F3 00 9E F8 E3 FF" +
	" B9 FF B2 FF AD 01 00 00 00 00 20 00 F8 FF E0 FF 96 FF 02 04 08 00 00 00 00 00 00 00 00 00"

func TestParseHeadTracking(t *testing.T) {
	want := HeadTracking{Orientation: [3]int16{-23247, 243, -1890}, HorizontalAccel: -71, VerticalAccel: -78}
	raw := unhex(t, capturedSample)
	if got, ok := ParseHeadTracking(raw); !ok || got != want {
		t.Errorf("captured sample: %+v, %v; want %+v", got, ok, want)
	}

	// From sequence number 128 on, the number takes two bytes and moves the
	// rest of the packet by one.
	long := append([]byte{}, raw[:12]...)
	long[10]++
	long = append(long, 0x08, 0x81, 0x01)
	long = append(long, raw[14:]...)
	if got, ok := ParseHeadTracking(long); !ok || got != want {
		t.Errorf("two-byte sequence number: %+v, %v; want %+v", got, ok, want)
	}

	for name, p := range map[string][]byte{
		"acknowledgement": unhex(t, "04 00 04 00 17 00 00 00 10 00 08 00 08 50 10 03 4A 02 08 10"),
		"component list": unhex(t, "04 00 04 00 17 00 00 04 00 00 34 00 06 00 00 06 41 50 00 00 00 80 00 00 41 4F 50 00"+
			" 00 80 00 00 52 54 50 00 00 80 00 00 42 54 4D 00 00 80 00 00 44 53 50 31 00 80 00 00 44 53 50 32 00 80 00 00"),
		"truncated": raw[:40],
		"too short": raw[:8],
	} {
		if got, ok := ParseHeadTracking(p); ok {
			t.Errorf("%s: parsed as a sample: %+v", name, got)
		}
	}
}

func TestHeadTrackingPacket(t *testing.T) {
	want := HeadTracking{Orientation: [3]int16{19000, -1200, 3400}, HorizontalAccel: 512, VerticalAccel: -300}
	for _, seq := range []uint32{1, 127, 128, 70000} {
		if got, ok := ParseHeadTracking(HeadTrackingPacket(seq, want)); !ok || got != want {
			t.Errorf("sequence %d: %+v, %v; want %+v", seq, got, ok, want)
		}
	}
}

func TestHeadTrackingRequests(t *testing.T) {
	for name, tc := range map[string]struct{ got, want []byte }{
		"start": {StartHeadTracking(), unhex(t, "04 00 04 00 17 00 00 00 10 00 0F 00 08 73 42 0B 08 10 10 02 1A 05 01 40 9C 00 00")},
		"stop":  {StopHeadTracking(), unhex(t, "04 00 04 00 17 00 00 00 10 00 0F 00 08 75 42 0B 08 10 10 02 1A 05 01 00 00 00 00")},
		"legacy start": {StartHeadTrackingLegacy(),
			unhex(t, "04 00 04 00 17 00 00 00 10 00 10 00 08 A1 02 42 0B 08 0E 10 02 1A 05 01 40 9C 00 00")},
		"legacy stop": {StopHeadTrackingLegacy(),
			unhex(t, "04 00 04 00 17 00 00 00 10 00 11 00 08 7E 10 02 42 0B 08 4E 10 02 1A 05 01 00 00 00 00")},
	} {
		if !bytes.Equal(tc.got, tc.want) {
			t.Errorf("%s: % X, want % X", name, tc.got, tc.want)
		}
	}
}
