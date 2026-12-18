package att

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"testing"
	"time"
)

// fakeAirPods is an in-memory ATT server with a few attributes.
type fakeAirPods struct {
	mu      sync.Mutex
	in      chan []byte // host -> AirPods
	out     chan []byte // AirPods -> host
	attrs   map[uint16][]byte
	written [][]byte // PDUs the host sent that aren't requests we answer
	closed  chan struct{}
	once    sync.Once
}

func newFake() *fakeAirPods {
	f := &fakeAirPods{in: make(chan []byte, 16), out: make(chan []byte, 16), attrs: map[uint16][]byte{}, closed: make(chan struct{})}
	go f.serve()
	return f
}

func (f *fakeAirPods) serve() {
	for {
		select {
		case p := <-f.in:
			f.mu.Lock()
			switch p[0] {
			case opReadReq:
				h := binary.LittleEndian.Uint16(p[1:])
				if v, ok := f.attrs[h]; ok {
					f.out <- append([]byte{opReadResp}, v...)
				} else {
					f.out <- []byte{opError, opReadReq, p[1], p[2], errAttrNotFound}
				}
			case opWriteReq:
				h := binary.LittleEndian.Uint16(p[1:])
				f.attrs[h] = append([]byte(nil), p[3:]...)
				f.out <- []byte{opWriteResp}
			default:
				f.written = append(f.written, p)
			}
			f.mu.Unlock()
		case <-f.closed:
			return
		}
	}
}

func (f *fakeAirPods) ReadPacket() ([]byte, error) {
	select {
	case p := <-f.out:
		return p, nil
	case <-f.closed:
		return nil, errors.New("closed")
	}
}

func (f *fakeAirPods) WritePacket(p []byte) error {
	select {
	case f.in <- append([]byte(nil), p...):
		return nil
	case <-f.closed:
		return errors.New("closed")
	}
}

func (f *fakeAirPods) Close() error {
	f.once.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeAirPods) sent() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.written...)
}

func TestClient(t *testing.T) {
	f := newFake()
	f.attrs[HandleLoudSoundReduction] = []byte{0x01}
	notes := make(chan []byte, 4)
	c := NewClient(f, func(h uint16, v []byte) { notes <- append([]byte{byte(h)}, v...) })
	go c.Run()
	ctx := context.Background()

	v, err := c.Read(ctx, HandleLoudSoundReduction)
	if err != nil || !bytes.Equal(v, []byte{0x01}) {
		t.Fatalf("read = %x, %v", v, err)
	}
	var ae *Error
	if _, err := c.Read(ctx, 0x77); !errors.As(err, &ae) || ae.Code != errAttrNotFound || ae.Handle != 0x77 {
		t.Errorf("missing attribute: %v", err)
	}
	if err := c.Subscribe(ctx, HandleTransparency); err != nil {
		t.Fatal(err)
	}
	if got := f.attrs[HandleTransparency+1]; !bytes.Equal(got, []byte{0x01}) {
		t.Errorf("CCCD = %x", got)
	}

	// Notifications reach the callback; indications are confirmed.
	f.out <- []byte{opNotification, 0x18, 0x00, 0xAA}
	f.out <- []byte{opIndication, 0x2A, 0x00, 0xBB}
	for _, want := range [][]byte{{0x18, 0xAA}, {0x2A, 0xBB}} {
		select {
		case got := <-notes:
			if !bytes.Equal(got, want) {
				t.Errorf("notification %x, want %x", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no notification")
		}
	}
	// Requests from the AirPods are refused instead of left waiting.
	f.out <- []byte{opReadByGroupType, 0x01, 0x00, 0xFF, 0xFF, 0x00, 0x28}
	f.out <- []byte{opExchangeMTU, 0xA0, 0x02}
	deadline := time.Now().Add(2 * time.Second)
	for len(f.sent()) < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	want := [][]byte{{opConfirmation}, {opError, opReadByGroupType, 0x01, 0x00, errAttrNotFound}, {opError, opExchangeMTU, 0x00, 0x00, errRequestNotSupp}}
	if got := f.sent(); len(got) != 3 || !bytes.Equal(got[0], want[0]) || !bytes.Equal(got[1], want[1]) || !bytes.Equal(got[2], want[2]) {
		t.Errorf("host sent %x", got)
	}

	c.Close()
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("not done after Close")
	}
	if _, err := c.Read(ctx, HandleLoudSoundReduction); err == nil {
		t.Error("read after close")
	}
}

func TestTransparencyLayout(t *testing.T) {
	voice := float32(0.25)
	in := Transparency{Enabled: true, OwnVoice: &voice,
		Left:  Ear{EQ: [8]float32{1, 2, 3, 4, 5, 6, 7, 8}, Amplification: -0.5, Tone: 0.25, ConversationBoost: true, NoiseReduction: 0.75},
		Right: Ear{Amplification: 0.5, Tone: -0.25, NoiseReduction: 0.1}}
	b := in.Encode()
	if len(b) != 104 || math.Float32frombits(binary.LittleEndian.Uint32(b[0:])) != 1 ||
		math.Float32frombits(binary.LittleEndian.Uint32(b[36:])) != -0.5 || math.Float32frombits(binary.LittleEndian.Uint32(b[44:])) != 1 {
		t.Fatalf("encoded %x", b)
	}
	out, err := ParseTransparency(b)
	if err != nil || out.Enabled != in.Enabled || out.Left != in.Left || out.Right != in.Right || out.OwnVoice == nil || *out.OwnVoice != voice {
		t.Fatalf("round trip = %+v, %v", out, err)
	}
	in.OwnVoice = nil
	if b := in.Encode(); len(b) != 100 {
		t.Errorf("without own voice: %d bytes", len(b))
	}
	if _, err := ParseTransparency(make([]byte, 99)); err == nil {
		t.Error("short value accepted")
	}
	// NaN reads as zero.
	nan := make([]byte, 100)
	binary.LittleEndian.PutUint32(nan[36:], math.Float32bits(float32(math.NaN())))
	if tr, _ := ParseTransparency(nan); tr.Left.Amplification != 0 {
		t.Error("NaN kept")
	}
}

func TestHearingAidLayout(t *testing.T) {
	raw := make([]byte, 108)
	copy(raw, []byte{0x02, 0x02, 0x60, 0x00})
	binary.LittleEndian.PutUint32(raw[4:], math.Float32bits(35))  // left 250 Hz: 35 dB HL
	binary.LittleEndian.PutUint32(raw[80:], math.Float32bits(60)) // right 8 kHz
	binary.LittleEndian.PutUint32(raw[100:], math.Float32bits(0.5))
	raw[104], raw[107] = 0xDE, 0xAD // unknown tail
	h, err := ParseHearingAid(raw)
	if err != nil || h.Left.EQ[0] != 35 || h.Right.EQ[7] != 60 || h.OwnVoice != 0.5 {
		t.Fatalf("parse = %+v, %v", h, err)
	}
	h.Left.EQ[1] = 40
	h.Right.ConversationBoost = true
	b := h.Encode()
	if len(b) != 108 || !bytes.Equal(b[:4], []byte{0x02, 0x02, 0x64, 0x00}) || b[104] != 0xDE || b[107] != 0xAD {
		t.Fatalf("encoded head/tail % x ... % x", b[:4], b[104:])
	}
	back, _ := ParseHearingAid(b)
	if back.Left.EQ[1] != 40 || back.Left.EQ[0] != 35 || !back.Right.ConversationBoost {
		t.Errorf("round trip = %+v", back)
	}
	if raw[2] != 0x60 {
		t.Error("Encode changed the value it was parsed from")
	}
	if _, err := ParseHearingAid(make([]byte, 103)); err == nil {
		t.Error("short value accepted")
	}
	if b := (HearingAid{}).Encode(); len(b) != 104 || b[0] != 0x02 || b[2] != 0x64 {
		t.Errorf("fresh value % x", b[:4])
	}
}

func TestLoudSoundReduction(t *testing.T) {
	if on, err := ParseLoudSoundReduction([]byte{0x01}); !on || err != nil {
		t.Error("on")
	}
	if on, _ := ParseLoudSoundReduction([]byte{0x00}); on {
		t.Error("off")
	}
	if _, err := ParseLoudSoundReduction(nil); err == nil {
		t.Error("empty accepted")
	}
	if !bytes.Equal(EncodeLoudSoundReduction(true), []byte{1}) || !bytes.Equal(EncodeLoudSoundReduction(false), []byte{0}) {
		t.Error("encode")
	}
}
