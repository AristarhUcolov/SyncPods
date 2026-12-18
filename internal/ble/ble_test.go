package ble

import (
	"encoding/hex"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseProximityAirPodsPro(t *testing.T) {
	// 07 19 01 | 0e 20 | status 0x2B (primary left, both in ear, bit0) |
	// battery 0x98 (left/current 80%, right 90%) | case 0x16 (case 60%, left charging) |
	// lid 0x31 | color 0x00 | conn 0x05 | 16 bytes encrypted.
	data := mustHex(t, "0719010e202b98163100050102030405060708090a0b0c0d0e0f10")
	p, err := ParseManufacturerData(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.ProductID != 0x200E {
		t.Fatalf("product = %#04x, want 0x200e", p.ProductID)
	}
	if !p.Paired {
		t.Error("expected paired")
	}
	if !p.PrimaryLeft {
		t.Error("expected primary left")
	}
	if p.Left.Battery != 80 || p.Right.Battery != 90 {
		t.Errorf("battery L=%d R=%d, want 80/90", p.Left.Battery, p.Right.Battery)
	}
	if p.Case.Battery != 60 {
		t.Errorf("case = %d, want 60", p.Case.Battery)
	}
	if !p.Left.Charging || p.Right.Charging || p.Case.Charging {
		t.Errorf("charging flags wrong: %+v %+v %+v", p.Left, p.Right, p.Case)
	}
	if !p.Left.InEar || !p.Right.InEar {
		t.Errorf("expected both in ear: %+v %+v", p.Left, p.Right)
	}
	if p.InEarCount() != 2 {
		t.Errorf("in ear count = %d", p.InEarCount())
	}
	if !p.HasColor || p.Color != 0 {
		t.Errorf("color = %d", p.Color)
	}
	if len(p.Encrypted) != 16 {
		t.Errorf("encrypted len = %d", len(p.Encrypted))
	}
}

func TestParseProximityFlipped(t *testing.T) {
	// Status 0x02: the broadcasting pod is the RIGHT one and it is in the ear;
	// the other (left) pod is out of the ear. Battery 0x5A: right 100%, left 50%.
	// Case byte 0x2F: case unknown, flags 0x2 -> other (left) charging.
	data := mustHex(t, "0719010e20025a2f")
	p, err := ParseManufacturerData(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.PrimaryLeft {
		t.Fatal("expected primary right")
	}
	if p.Right.Battery != 100 || p.Left.Battery != 50 {
		t.Errorf("battery L=%d R=%d, want 50/100", p.Left.Battery, p.Right.Battery)
	}
	if p.Case.Known() {
		t.Errorf("case should be unknown, got %d", p.Case.Battery)
	}
	if !p.Right.InEar || p.Left.InEar {
		t.Errorf("in-ear wrong: L=%v R=%v", p.Left.InEar, p.Right.InEar)
	}
	if !p.Left.Charging || p.Right.Charging {
		t.Errorf("charging wrong: L=%v R=%v", p.Left.Charging, p.Right.Charging)
	}
	if p.HasLid {
		t.Error("short message should not report lid")
	}
}

func TestParseSkipsOtherRecords(t *testing.T) {
	// A "nearby info" record (0x10) followed by a proximity pairing record.
	data := mustHex(t, "100500112233440719011420229977")
	p, err := ParseManufacturerData(data)
	if err != nil {
		t.Fatal(err)
	}
	if p.ProductID != 0x2014 {
		t.Fatalf("product = %#04x", p.ProductID)
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "07", "0719", "100512", "0c0e00aabbcc"} {
		if _, err := ParseManufacturerData(mustHex(t, s)); err == nil {
			t.Errorf("%q: expected error", s)
		}
	}
}

func TestResolveRPASpecVector(t *testing.T) {
	// Bluetooth Core Specification, Vol 3, Part H, Appendix D.7:
	// IRK ec0234a357c8ad05341010a60a397d9b, prand 708194 -> hash 0dfbaa.
	irk := mustHex(t, "ec0234a357c8ad05341010a60a397d9b")
	addr, err := ParseAddress("70:81:94:0D:FB:AA")
	if err != nil {
		t.Fatal(err)
	}
	if !ResolveRPA(irk, addr) {
		t.Fatal("spec vector did not resolve")
	}
	// Reversed key order must work too.
	rev := make([]byte, 16)
	for i := range irk {
		rev[15-i] = irk[i]
	}
	if !ResolveRPA(rev, addr) {
		t.Fatal("reversed key did not resolve")
	}
	other, _ := ParseAddress("70:81:94:0D:FB:AB")
	if ResolveRPA(irk, other) {
		t.Fatal("wrong hash resolved")
	}
	static, _ := ParseAddress("F0:81:94:0D:FB:AA")
	if ResolveRPA(irk, static) {
		t.Fatal("non-resolvable address resolved")
	}
}

func TestAddressRoundTrip(t *testing.T) {
	a, err := ParseAddress("aa-bb-cc-dd-ee-0f")
	if err != nil {
		t.Fatal(err)
	}
	if a.String() != "AA:BB:CC:DD:EE:0F" {
		t.Fatalf("got %s", a)
	}
	if _, err := ParseAddress("AA:BB"); err == nil {
		t.Fatal("expected error")
	}
}
