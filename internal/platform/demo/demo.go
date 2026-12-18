// Package demo is a simulated platform with a pair of AirPods Pro 2. It speaks
// real AAP packets and broadcasts real proximity advertisements, so the whole
// stack (protocol, engine, UI) can be tried without hardware:
//
//	syncpods --demo
package demo

import (
	"context"
	"crypto/aes"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Address of the simulated Classic device.
const Address = "AC:DE:48:00:11:22"

// productID is AirPods Pro 2 (USB-C).
const productID = 0x2024

var demoIRK = []byte{0x1f, 0x6c, 0x2b, 0x9a, 0x55, 0x03, 0xe1, 0x7d, 0x42, 0xb8, 0x0c, 0x91, 0x6e, 0x27, 0xd4, 0x38}

// Backend implements platform.Backend with a simulated device.
type Backend struct {
	log *slog.Logger
	// OpenURLFunc opens links with the real OS (optional).
	OpenURLFunc func(string) error
	// Lang is reported as the system language (optional).
	Lang string
	// NotifyFunc shows notifications with the real OS (optional).
	NotifyFunc func(platform.Notification) error

	mu        sync.Mutex
	events    chan<- platform.Event
	scanning  bool
	connected bool
	autostart bool
	bleAddr   string
	dev       *device
	media     *media
	volume    *volume
}

// New creates a demo backend.
func New(log *slog.Logger) *Backend {
	if log == nil {
		log = slog.Default()
	}
	return &Backend{
		log:       log,
		connected: true,
		bleAddr:   resolvableAddress(demoIRK, [3]byte{0x5A, 0x11, 0x22}),
		dev:       newDevice(),
		media:     &media{playing: true, log: log},
		volume:    &volume{level: 0.6},
	}
}

func (b *Backend) Name() string { return "demo" }

func (b *Backend) Caps() platform.Caps {
	return platform.Caps{AAP: true, BLE: true, Media: true, Volume: true, Balance: true,
		ConnectControl: true, Notifications: true, Autostart: true, Demo: true}
}

func (b *Backend) emit(ev platform.Event) {
	b.mu.Lock()
	ch := b.events
	b.mu.Unlock()
	if ch != nil {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (b *Backend) classic() platform.Device {
	b.mu.Lock()
	connected := b.connected
	b.mu.Unlock()
	return platform.Device{Address: Address, Name: b.dev.getName(), Connected: connected, Paired: true,
		Apple: true, ProductID: productID, AAP: true, Audio: true}
}

// Run emits the adapter, the device and periodic advertisements.
func (b *Backend) Run(ctx context.Context, events chan<- platform.Event) error {
	b.mu.Lock()
	b.events = events
	b.mu.Unlock()
	b.emit(platform.Adapter{Present: true, Powered: true, Name: "SyncPods Demo Adapter"})
	b.emit(b.classic())

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	drain := time.NewTicker(90 * time.Second)
	defer drain.Stop()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-drain.C:
			b.dev.drain()
		case <-tick.C:
			n++
			b.mu.Lock()
			scanning := b.scanning
			b.mu.Unlock()
			if !scanning {
				continue
			}
			b.emit(platform.Advertisement{Address: b.bleAddr, RSSI: -48 + rand.IntN(6),
				Data: b.dev.advertisement(), At: time.Now()})
			if n%3 == 0 {
				b.emit(platform.Advertisement{Address: "6B:22:33:44:55:66", RSSI: -86 - rand.IntN(6),
					Data: strangerAdvertisement(), At: time.Now()})
			}
		}
	}
}

func (b *Backend) SetScanning(on bool) {
	b.mu.Lock()
	b.scanning = on
	b.mu.Unlock()
}

func (b *Backend) OpenAAP(ctx context.Context, address string) (aap.Transport, error) {
	b.mu.Lock()
	connected := b.connected
	b.mu.Unlock()
	if !connected || platform.NormalizeAddress(address) != Address {
		return nil, errors.New("demo: device not connected")
	}
	return b.dev.newSession(), nil
}

func (b *Backend) Connect(ctx context.Context, address string) error {
	b.mu.Lock()
	b.connected = true
	b.mu.Unlock()
	b.emit(b.classic())
	return nil
}

func (b *Backend) Disconnect(ctx context.Context, address string) error {
	b.mu.Lock()
	b.connected = false
	b.mu.Unlock()
	b.dev.closeSession()
	b.emit(b.classic())
	return nil
}

func (b *Backend) Media() platform.Media   { return b.media }
func (b *Backend) Volume() platform.Volume { return b.volume }

func (b *Backend) Notify(n platform.Notification) error {
	b.log.Info("demo notification", "title", n.Title, "body", n.Body)
	if b.NotifyFunc != nil {
		return b.NotifyFunc(n)
	}
	return nil
}

func (b *Backend) Autostart() (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.autostart, nil
}

func (b *Backend) SetAutostart(on bool) error {
	b.mu.Lock()
	b.autostart = on
	b.mu.Unlock()
	return nil
}

func (b *Backend) OpenURL(url string) error {
	if b.OpenURLFunc != nil {
		return b.OpenURLFunc(url)
	}
	b.log.Info("demo open url", "url", url)
	return nil
}

func (b *Backend) SystemLanguage() string {
	if b.Lang != "" {
		return b.Lang
	}
	return "en-US"
}

// Playing reports whether the simulated media player is playing.
func (b *Backend) Playing() bool {
	b.media.mu.Lock()
	defer b.media.mu.Unlock()
	return b.media.playing
}

// DemoAction simulates physical interactions with the AirPods.
func (b *Backend) DemoAction(action string) error {
	d := b.dev
	switch action {
	case "remove-left":
		d.setEar(aap.OutOfEar, keepEar)
	case "remove-right":
		d.setEar(keepEar, aap.OutOfEar)
	case "insert-left":
		d.setEar(aap.InEar, keepEar)
	case "insert-right":
		d.setEar(keepEar, aap.InEar)
	case "remove-both":
		d.setEar(aap.OutOfEar, aap.OutOfEar)
	case "insert-both":
		d.setEar(aap.InEar, aap.InEar)
	case "case-both":
		d.setEar(aap.InCase, aap.InCase)
	case "low-battery":
		d.setBattery(9, 12)
	case "charge":
		d.setBattery(100, 100)
	case "conversation":
		go d.conversation()
	case "toggle-playback":
		b.media.mu.Lock()
		b.media.playing = !b.media.playing
		b.media.mu.Unlock()
	default:
		return errors.New("demo: unknown action " + action)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Simulated AirPods

type device struct {
	mu       sync.Mutex
	name     string
	mode     aap.ListeningMode
	cycle    byte
	controls map[aap.ControlID]byte
	left     int
	right    int
	caseLvl  int
	caseChg  bool
	leftEar  aap.EarState
	rightEar aap.EarState
	lidCount byte
	session  *session
}

func newDevice() *device {
	return &device{
		name:  "AirPods Pro",
		mode:  aap.ModeANC,
		cycle: aap.MaskFromModes([]aap.ListeningMode{aap.ModeTransparency, aap.ModeANC, aap.ModeAdaptive}),
		controls: map[aap.ControlID]byte{
			aap.CtlConversationAwareness: aap.On,
			aap.CtlPersonalizedVolume:    aap.Off,
			aap.CtlOneBudANC:             aap.Off,
			aap.CtlVolumeSwipe:           aap.On,
			aap.CtlEarDetection:          aap.On,
			aap.CtlAdaptiveStrength:      50,
			aap.CtlPressSpeed:            0,
			aap.CtlPressHoldDuration:     0,
			aap.CtlAllowOffOption:        aap.On,
		},
		left: 92, right: 87, caseLvl: 64, caseChg: true,
		leftEar: aap.InEar, rightEar: aap.InEar,
	}
}

func (d *device) getName() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.name
}

func (d *device) newSession() *session {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session != nil {
		d.session.close()
	}
	s := &session{dev: d, out: make(chan []byte, 128), closed: make(chan struct{})}
	d.session = s
	return s
}

func (d *device) closeSession() {
	d.mu.Lock()
	s := d.session
	d.session = nil
	d.mu.Unlock()
	if s != nil {
		s.close()
	}
}

func (d *device) push(p []byte) {
	d.mu.Lock()
	s := d.session
	d.mu.Unlock()
	if s != nil {
		s.push(p)
	}
}

// keepEar leaves a pod's position unchanged in setEar.
const keepEar aap.EarState = 0xFF

func (d *device) setEar(left, right aap.EarState) {
	d.mu.Lock()
	if left != keepEar {
		d.leftEar = left
	}
	if right != keepEar {
		d.rightEar = right
	}
	pkt := earPacket(d.leftEar, d.rightEar)
	d.mu.Unlock()
	d.push(pkt)
}

func (d *device) setBattery(l, r int) {
	d.mu.Lock()
	d.left, d.right = l, r
	pkt := d.batteryPacketLocked()
	d.mu.Unlock()
	d.push(pkt)
}

func (d *device) drain() {
	d.mu.Lock()
	if d.leftEar == aap.InEar && d.left > 5 {
		d.left--
	}
	if d.rightEar == aap.InEar && d.right > 5 {
		d.right--
	}
	if d.caseChg && d.caseLvl < 100 {
		d.caseLvl++
	}
	pkt := d.batteryPacketLocked()
	d.mu.Unlock()
	d.push(pkt)
}

func (d *device) conversation() {
	d.mu.Lock()
	on := d.controls[aap.CtlConversationAwareness] == aap.On
	d.mu.Unlock()
	if !on {
		return
	}
	for _, lvl := range []byte{1, 2, 2, 3, 4, 6, 8, 9} {
		d.push([]byte{0x04, 0x00, 0x04, 0x00, 0x4B, 0x00, 0x02, 0x00, 0x01, lvl})
		time.Sleep(900 * time.Millisecond)
	}
}

func (d *device) batteryPacketLocked() []byte {
	st := func(charging bool) byte {
		if charging {
			return byte(aap.BatteryCharging)
		}
		return byte(aap.BatteryDischarging)
	}
	leftChg := d.leftEar == aap.InCase
	rightChg := d.rightEar == aap.InCase
	return []byte{0x04, 0x00, 0x04, 0x00, 0x04, 0x00, 0x03,
		byte(aap.ComponentRight), 0x01, byte(d.right), st(rightChg), 0x01,
		byte(aap.ComponentLeft), 0x01, byte(d.left), st(leftChg), 0x01,
		byte(aap.ComponentCase), 0x01, byte(d.caseLvl), st(d.caseChg), 0x01}
}

func earPacket(primary, secondary aap.EarState) []byte {
	return []byte{0x04, 0x00, 0x04, 0x00, 0x06, 0x00, byte(primary), byte(secondary)}
}

func (d *device) infoPacketLocked() []byte {
	p := []byte{0x04, 0x00, 0x04, 0x00, 0x1D, 0x00, 0x02, 0xED, 0x00, 0x04, 0x00}
	for _, s := range []string{d.name, "A3048", "Apple Inc.", "H7DEMO0SYNC1", "7E93", "7E93", "1.0.0",
		"com.apple.accessory.updater.app.71", "H7DEMO0LEFT1", "H7DEMO0RGHT1"} {
		p = append(p, s...)
		p = append(p, 0)
	}
	return p
}

// advertisement builds a proximity pairing message for the current state.
func (d *device) advertisement() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lidCount = (d.lidCount + 1) & 0x07
	nib := func(v int) byte { return byte(min(10, (v+5)/10)) }
	status := byte(0x20) // the left pod is broadcasting
	if d.leftEar == aap.InEar {
		status |= 0x02
	}
	if d.rightEar == aap.InEar {
		status |= 0x08
	}
	if d.leftEar == aap.InCase {
		status |= 0x40
	}
	if d.leftEar == aap.InCase && d.rightEar == aap.InCase {
		status |= 0x04
	}
	flags := byte(0)
	if d.leftEar == aap.InCase {
		flags |= 0x01
	}
	if d.rightEar == aap.InCase {
		flags |= 0x02
	}
	if d.caseChg {
		flags |= 0x04
	}
	msg := []byte{0x07, 0x19, 0x01, byte(productID & 0xFF), byte(productID >> 8), status,
		nib(d.left) | nib(d.right)<<4, nib(d.caseLvl) | flags<<4, d.lidCount, 0x00, 0x05}
	return append(msg, make([]byte, 16)...)
}

func strangerAdvertisement() []byte {
	msg := []byte{0x07, 0x19, 0x01, 0x13, 0x20, 0x2A, 0x77, 0x35, 0x02, 0x00, 0x04}
	return append(msg, make([]byte, 16)...)
}

// ---------------------------------------------------------------------------
// AAP session

type session struct {
	dev      *device
	out      chan []byte
	closed   chan struct{}
	once     sync.Once
	headMu   sync.Mutex
	headStop chan struct{}
}

func (s *session) push(p []byte) {
	select {
	case s.out <- p:
	case <-s.closed:
	default:
	}
}

func (s *session) ReadPacket() ([]byte, error) {
	select {
	case p := <-s.out:
		return p, nil
	case <-s.closed:
		return nil, errors.New("demo: connection closed")
	}
}

func (s *session) WritePacket(p []byte) error {
	select {
	case <-s.closed:
		return errors.New("demo: connection closed")
	default:
	}
	s.handle(p)
	return nil
}

func (s *session) Close() error {
	s.close()
	return nil
}

func (s *session) close() {
	s.once.Do(func() {
		close(s.closed)
		s.stopHead()
	})
}

func (s *session) handle(p []byte) {
	if len(p) >= 6 && p[0] == 0x00 && p[4] == 0x01 {
		// Handshake: acknowledge.
		s.push([]byte{0x01, 0x00, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
		return
	}
	pkt, ok := aap.Decode(p)
	if !ok {
		return
	}
	d := s.dev
	switch pkt.Opcode {
	case aap.OpNotifications:
		d.mu.Lock()
		pkts := [][]byte{
			d.batteryPacketLocked(),
			earPacket(d.leftEar, d.rightEar),
			aap.SetListeningMode(d.mode),
			aap.Control(aap.CtlListeningModeCycle, d.cycle),
		}
		for id, v := range d.controls {
			pkts = append(pkts, aap.Control(id, v))
		}
		pkts = append(pkts, d.infoPacketLocked())
		d.mu.Unlock()
		for _, q := range pkts {
			s.push(q)
		}
	case aap.OpProximityKeysReq:
		resp := []byte{0x04, 0x00, 0x04, 0x00, 0x31, 0x00, 0x01, 0x01, 0x00, 0x10, 0x00}
		s.push(append(resp, demoIRK...))
	case aap.OpControl:
		cv, err := aap.ParseControl(pkt.Payload)
		if err != nil {
			return
		}
		d.mu.Lock()
		switch cv.ID {
		case aap.CtlListeningMode:
			d.mode = aap.ListeningMode(cv.Data[0])
		case aap.CtlListeningModeCycle:
			d.cycle = cv.Data[0]
		default:
			d.controls[cv.ID] = cv.Data[0]
		}
		d.mu.Unlock()
		s.push(aap.Control(cv.ID, cv.Data[:]...))
	case aap.OpRename:
		if len(pkt.Payload) >= 3 {
			n := int(pkt.Payload[1])
			if 3+n <= len(pkt.Payload) {
				d.mu.Lock()
				d.name = string(pkt.Payload[3 : 3+n])
				info := d.infoPacketLocked()
				d.mu.Unlock()
				s.push(info)
			}
		}
	case aap.OpHeadTracking:
		if len(pkt.Payload) > 4 && pkt.Payload[4] == 0x10 {
			s.startHead()
		} else {
			s.stopHead()
		}
	}
}

func (s *session) startHead() {
	s.headMu.Lock()
	defer s.headMu.Unlock()
	if s.headStop != nil {
		return
	}
	stop := make(chan struct{})
	s.headStop = stop
	go func() {
		t := time.NewTicker(40 * time.Millisecond)
		defer t.Stop()
		start := time.Now()
		for {
			select {
			case <-stop:
				return
			case <-s.closed:
				return
			case <-t.C:
				x := time.Since(start).Seconds()
				yaw := int16(9000 * math.Sin(x*0.7))
				pitch := int16(2500 * math.Sin(x*1.3))
				roll := int16(1200 * math.Sin(x*0.9))
				p := make([]byte, 60)
				copy(p, []byte{0x04, 0x00, 0x04, 0x00, 0x17, 0x00})
				binary.LittleEndian.PutUint16(p[43:], uint16(yaw))
				binary.LittleEndian.PutUint16(p[45:], uint16(pitch))
				binary.LittleEndian.PutUint16(p[47:], uint16(roll))
				binary.LittleEndian.PutUint16(p[51:], uint16(int16(300*math.Sin(x*2))))
				binary.LittleEndian.PutUint16(p[53:], uint16(int16(200*math.Cos(x*2))))
				s.push(p)
			}
		}
	}()
}

func (s *session) stopHead() {
	s.headMu.Lock()
	defer s.headMu.Unlock()
	if s.headStop != nil {
		close(s.headStop)
		s.headStop = nil
	}
}

// ---------------------------------------------------------------------------
// Host media and volume

type media struct {
	mu      sync.Mutex
	playing bool
	log     *slog.Logger
}

func (m *media) PauseIfPlaying() (bool, any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.playing {
		return false, nil, nil
	}
	m.playing = false
	m.log.Info("demo media paused")
	return true, "demo", nil
}

func (m *media) Resume(token any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.playing = true
	m.log.Info("demo media resumed")
	return nil
}

func (m *media) Command(cmd platform.MediaCommand) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch cmd {
	case platform.MediaPlayPause:
		m.playing = !m.playing
	case platform.MediaPlay:
		m.playing = true
	case platform.MediaPause:
		m.playing = false
	}
	m.log.Info("demo media command", "cmd", cmd)
	return nil
}

type volume struct {
	mu      sync.Mutex
	level   float64
	balance float64
}

func (v *volume) Volume() (float64, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.level, nil
}

func (v *volume) SetVolume(x float64) error {
	v.mu.Lock()
	v.level = math.Max(0, math.Min(1, x))
	v.mu.Unlock()
	return nil
}

func (v *volume) Balance() (float64, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.balance, nil
}

func (v *volume) SetBalance(b float64) error {
	v.mu.Lock()
	v.balance = math.Max(-1, math.Min(1, b))
	v.mu.Unlock()
	return nil
}

// resolvableAddress builds an RPA "prand || ah(irk, prand)".
func resolvableAddress(irk []byte, prand [3]byte) string {
	prand[0] = prand[0]&0x3F | 0x40
	block, _ := aes.NewCipher(irk)
	var in, out [16]byte
	copy(in[13:], prand[:])
	block.Encrypt(out[:], in[:])
	a := [6]byte{prand[0], prand[1], prand[2], out[13], out[14], out[15]}
	const hexd = "0123456789ABCDEF"
	buf := make([]byte, 0, 17)
	for i, x := range a {
		if i > 0 {
			buf = append(buf, ':')
		}
		buf = append(buf, hexd[x>>4], hexd[x&0x0F])
	}
	return string(buf)
}
