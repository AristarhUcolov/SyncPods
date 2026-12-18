package demo

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/att"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// The simulated AirPods' ATT attributes, as LibrePods describes them.
func demoATTValues() map[uint16][]byte {
	voice := float32(0.5)
	tr := att.Transparency{Enabled: true, OwnVoice: &voice,
		Left:  att.Ear{Amplification: 0.1, Tone: 0.2, NoiseReduction: 0.3},
		Right: att.Ear{Amplification: 0.3, Tone: 0.2, NoiseReduction: 0.3}}
	ha := att.HearingAid{OwnVoice: 0.5}
	for i := range ha.Left.EQ {
		ha.Left.EQ[i], ha.Right.EQ[i] = float32(15+5*i), float32(10+5*i) // a mild sloping loss
	}
	return map[uint16][]byte{
		att.HandleTransparency:       tr.Encode(),
		att.HandleLoudSoundReduction: att.EncodeLoudSoundReduction(true),
		att.HandleHearingAid:         ha.Encode(),
	}
}

// OpenATT opens the simulated ATT channel.
func (b *Backend) OpenATT(ctx context.Context, address string) (aap.Transport, error) {
	b.mu.Lock()
	connected := b.connected
	b.mu.Unlock()
	if !connected || platform.NormalizeAddress(address) != Address {
		return nil, errors.New("demo: device not connected")
	}
	return b.dev.newATTSession(), nil
}

type attSession struct {
	dev    *device
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

func (d *device) newATTSession() *attSession {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.att != nil {
		d.att.close()
	}
	s := &attSession{dev: d, out: make(chan []byte, 16), closed: make(chan struct{})}
	d.att = s
	return s
}

func (d *device) closeATTSession() {
	d.mu.Lock()
	s := d.att
	d.att = nil
	d.mu.Unlock()
	if s != nil {
		s.close()
	}
}

func (s *attSession) ReadPacket() ([]byte, error) {
	select {
	case p := <-s.out:
		return p, nil
	case <-s.closed:
		return nil, errors.New("demo: connection closed")
	}
}

func (s *attSession) WritePacket(p []byte) error {
	select {
	case <-s.closed:
		return errors.New("demo: connection closed")
	default:
	}
	if len(p) < 3 {
		return nil
	}
	h := binary.LittleEndian.Uint16(p[1:3])
	d := s.dev
	d.mu.Lock()
	var resp []byte
	switch p[0] {
	case 0x0A: // read request
		if v, ok := d.attValues[h]; ok {
			resp = append([]byte{0x0B}, v...)
		} else {
			resp = []byte{0x01, 0x0A, p[1], p[2], 0x0A}
		}
	case 0x12: // write request
		if _, ok := d.attValues[h]; ok {
			d.attValues[h] = append([]byte(nil), p[3:]...)
		}
		resp = []byte{0x13} // CCCDs (handle + 1) are accepted too
	}
	d.mu.Unlock()
	if resp != nil {
		select {
		case s.out <- resp:
		case <-s.closed:
		}
	}
	return nil
}

func (s *attSession) Close() error {
	s.close()
	return nil
}

func (s *attSession) close() {
	s.once.Do(func() { close(s.closed) })
}
