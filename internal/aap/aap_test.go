package aap

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"
)

func h(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEncodeControl(t *testing.T) {
	cases := []struct {
		name string
		got  []byte
		want string
	}{
		{"anc", SetListeningMode(ModeANC), "040004000900" + "0d02000000"},
		{"transparency", SetListeningMode(ModeTransparency), "040004000900" + "0d03000000"},
		{"adaptive", SetListeningMode(ModeAdaptive), "040004000900" + "0d04000000"},
		{"off", SetListeningMode(ModeOff), "040004000900" + "0d01000000"},
		{"ca on", ControlBool(CtlConversationAwareness, true), "040004000900" + "2801000000"},
		{"ca off", ControlBool(CtlConversationAwareness, false), "040004000900" + "2802000000"},
		{"cycle", SetListeningModeCycle([]ListeningMode{ModeANC, ModeTransparency}), "040004000900" + "1a06000000"},
		{"notifications", RequestNotifications(), "040004000f00ffffffff"},
		{"features", SetFeatures(0xFF), "040004004d00ff00000000000000"},
		{"keys", RequestProximityKeys(), "0400040030000500"},
		{"calls default", SetCallManagement(false), "040004000900" + "2400030000"},
		{"calls flipped", SetCallManagement(true), "040004000900" + "2400020000"},
		{"sleep", ControlBool(CtlSleepDetection, true), "040004000900" + "3501000000"},
		{"charge limit off", ControlBool(CtlDynamicEndOfCharge, false), "040004000900" + "3b02000000"},
		{"hearing aid on", SetHearingAid(true)[0], "040004000900" + "2c01010000"},
		{"hearing assist on", SetHearingAid(true)[1], "040004000900" + "3301000000"},
		{"hearing aid off", SetHearingAid(false)[0], "040004000900" + "2c01020000"},
		{"hearing assist off", SetHearingAid(false)[1], "040004000900" + "3302000000"},
		{"handshake", Handshake(), "00000400010002000000000000000000"},
	}
	for _, c := range cases {
		if got := hex.EncodeToString(c.got); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestRename(t *testing.T) {
	p, err := Rename("Pods")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hex.EncodeToString(p), "040004001a00"+"010400"+hex.EncodeToString([]byte("Pods")); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if _, err := Rename(""); err == nil {
		t.Error("empty name accepted")
	}
	if _, err := Rename(string(bytes.Repeat([]byte("x"), 33))); err == nil {
		t.Error("long name accepted")
	}
}

func TestModeMask(t *testing.T) {
	modes := ModesFromMask(0x0F)
	if len(modes) != 4 {
		t.Fatalf("got %v", modes)
	}
	if MaskFromModes([]ListeningMode{ModeOff, ModeAdaptive}) != 0x09 {
		t.Fatal("mask")
	}
	if m, ok := ParseListeningMode("adaptive"); !ok || m != ModeAdaptive {
		t.Fatal("parse")
	}
	if _, ok := ParseListeningMode("bogus"); ok {
		t.Fatal("bogus parsed")
	}
}

func TestParseBattery(t *testing.T) {
	raw := h(t, "040004000400"+"03"+"0201640201"+"0401630101"+"0801110201")
	pkt, ok := Decode(raw)
	if !ok || pkt.Opcode != OpBattery {
		t.Fatal("decode")
	}
	entries, err := ParseBattery(pkt.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries = %d", len(entries))
	}
	if entries[0].Component != ComponentRight || entries[0].Level != 100 || entries[0].Status != BatteryDischarging {
		t.Errorf("right = %+v", entries[0])
	}
	if entries[1].Component != ComponentLeft || entries[1].Level != 99 || entries[1].Status != BatteryCharging {
		t.Errorf("left = %+v", entries[1])
	}
	if entries[2].Component != ComponentCase || entries[2].Level != 17 {
		t.Errorf("case = %+v", entries[2])
	}
	if _, err := ParseBattery(h(t, "02020164")); err == nil {
		t.Error("short battery accepted")
	}
	// Optimized charging (status 5) still counts as charging.
	entries, err = ParseBattery(h(t, "01"+"0401500501"))
	if err != nil || len(entries) != 1 || entries[0].Status != BatteryOptimized || !entries[0].Status.Charging() || !entries[0].Available() {
		t.Errorf("optimized = %+v, %v", entries, err)
	}
	if BatteryDischarging.Charging() || BatteryDisconnected.Charging() {
		t.Error("discharging counted as charging")
	}
}

func TestCallManagement(t *testing.T) {
	for _, c := range []struct {
		data       [4]byte
		hangUp, ok bool
	}{
		{[4]byte{0x00, 0x03}, false, true},
		{[4]byte{0x00, 0x02}, true, true},
		{[4]byte{0x00, 0x00}, false, false},
	} {
		hangUp, ok := ControlValue{ID: CtlCallManagement, Data: c.data}.HangUpOnce()
		if hangUp != c.hangUp || ok != c.ok {
			t.Errorf("% x: got %v,%v want %v,%v", c.data, hangUp, ok, c.hangUp, c.ok)
		}
	}
}

func TestCustomEQ(t *testing.T) {
	p, err := SetCustomEQ(CustomEQ{On: true, Low: 65, Mid: 50, High: 70})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hex.EncodeToString(p), "040004006300"+"0500"+"01"+"02"+"413246"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	pkt, ok := Decode(p)
	if !ok || pkt.Opcode != OpCustomEQ {
		t.Fatal("decode")
	}
	eq, err := ParseCustomEQ(pkt.Payload)
	if err != nil || eq != (CustomEQ{On: true, Low: 65, Mid: 50, High: 70}) {
		t.Fatalf("parse = %+v, %v", eq, err)
	}
	off, _ := SetCustomEQ(CustomEQ{Low: 50, Mid: 50, High: 50})
	if got := hex.EncodeToString(off[6:]); got != "05000101323232" {
		t.Errorf("off = %s", got)
	}
	if _, err := SetCustomEQ(CustomEQ{Low: 101}); err == nil {
		t.Error("band above 100 accepted")
	}
	for _, bad := range []string{"050001023232", "05000103323232", "050001026e3232"} {
		if _, err := ParseCustomEQ(h(t, bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestParseDeviceInfo(t *testing.T) {
	payload := []byte{0x02, 0xed, 0x00, 0x04, 0x00}
	for _, s := range []string{"Artur's AirPods Pro", "A2084", "Apple Inc.", "GX8ZQ1ABCDEF",
		"6F21", "6F21", "1.0.0", "com.apple.accessory.updater.app.71", "H1ABCDEFG0123", "H1ABCDEFG0124"} {
		payload = append(payload, s...)
		payload = append(payload, 0)
	}
	info := ParseDeviceInfo(payload)
	if info.Name != "Artur's AirPods Pro" {
		t.Errorf("name = %q", info.Name)
	}
	if info.ModelNumber != "A2084" || info.Manufacturer != "Apple Inc." {
		t.Errorf("model/manufacturer = %q/%q", info.ModelNumber, info.Manufacturer)
	}
	if info.Serial != "GX8ZQ1ABCDEF" || info.SerialLeft != "H1ABCDEFG0123" || info.SerialRight != "H1ABCDEFG0124" {
		t.Errorf("serials = %q %q %q", info.Serial, info.SerialLeft, info.SerialRight)
	}
	if info.Firmware != "6F21" || info.FirmwareAlt != "" {
		t.Errorf("firmware = %q alt %q", info.Firmware, info.FirmwareAlt)
	}
	if info.Hardware != "1.0.0" {
		t.Errorf("hardware = %q", info.Hardware)
	}
}

func TestParseProximityKeys(t *testing.T) {
	irk := bytes.Repeat([]byte{0xAA}, 16)
	enc := bytes.Repeat([]byte{0xBB}, 16)
	payload := []byte{0x02, 0x01, 0x00, 0x10, 0x00}
	payload = append(payload, irk...)
	payload = append(payload, 0x04, 0x00, 0x10, 0x00)
	payload = append(payload, enc...)
	k, err := ParseProximityKeys(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(k.IRK, irk) || !bytes.Equal(k.EncKey, enc) {
		t.Fatalf("keys = %x / %x", k.IRK, k.EncKey)
	}
	if _, err := ParseProximityKeys([]byte{0x01, 0x01, 0x00, 0x10, 0x00, 0xAA}); err == nil {
		t.Fatal("truncated key accepted")
	}
}

// pipeTransport is an in-memory Transport for tests.
type pipeTransport struct {
	mu      sync.Mutex
	in      chan []byte
	written [][]byte
	closed  chan struct{}
	once    sync.Once
}

func newPipe() *pipeTransport {
	return &pipeTransport{in: make(chan []byte, 16), closed: make(chan struct{})}
}

func (p *pipeTransport) ReadPacket() ([]byte, error) {
	select {
	case b := <-p.in:
		return b, nil
	case <-p.closed:
		return nil, errors.New("closed")
	}
}

func (p *pipeTransport) WritePacket(b []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.written = append(p.written, append([]byte(nil), b...))
	return nil
}

func (p *pipeTransport) Close() error {
	p.once.Do(func() { close(p.closed) })
	return nil
}

func (p *pipeTransport) sent() [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([][]byte(nil), p.written...)
}

func TestClientHandshakeAndEvents(t *testing.T) {
	tr := newPipe()
	c := NewClient(tr, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := make(chan Event, 16)
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx, DefaultFeatureFlags, func(e Event) { events <- e }) }()

	tr.in <- h(t, "01000400000000000000") // handshake acknowledgement (non-standard)
	tr.in <- h(t, "040004000600"+"0001")
	tr.in <- h(t, "040004000900"+"0d02000000")
	tr.in <- h(t, "040004004b00"+"02000102")

	want := []string{"ready", "ear", "control", "conversation"}
	for i := 0; i < len(want); i++ {
		select {
		case e := <-events:
			var got string
			switch v := e.(type) {
			case ReadyEvent:
				got = "ready"
			case EarEvent:
				got = "ear"
				if v.Primary != InEar || v.Secondary != OutOfEar {
					t.Errorf("ear = %+v", v)
				}
			case ControlEvent:
				got = "control"
				if v.Value.ID != CtlListeningMode || ListeningMode(v.Value.Data[0]) != ModeANC {
					t.Errorf("control = %+v", v)
				}
			case ConversationEvent:
				got = "conversation"
				if v.Level != 2 {
					t.Errorf("level = %d", v.Level)
				}
			default:
				got = "other"
			}
			if got != want[i] {
				t.Fatalf("event %d = %s, want %s", i, got, want[i])
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timeout waiting for %s", want[i])
		}
	}

	sent := tr.sent()
	if len(sent) < 4 {
		t.Fatalf("sent %d packets", len(sent))
	}
	if !bytes.Equal(sent[0], Handshake()) {
		t.Errorf("first packet is not the handshake: %x", sent[0])
	}
	if !bytes.Equal(sent[1], SetFeatures(DefaultFeatureFlags)) || !bytes.Equal(sent[2], RequestNotifications()) {
		t.Errorf("init sequence wrong: %x %x", sent[1], sent[2])
	}

	if err := c.Send(SetListeningMode(ModeTransparency)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
	if err := c.Send(SetListeningMode(ModeOff)); !errors.Is(err, ErrClosed) {
		t.Fatalf("send after close: %v", err)
	}
}
