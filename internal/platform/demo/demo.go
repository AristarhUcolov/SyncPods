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
	"strconv"
	"strings"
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

// demoEncKey encrypts the exact levels in the simulated broadcasts.
var demoEncKey = []byte{0xa4, 0x19, 0x7c, 0x02, 0xd8, 0x5e, 0x33, 0xb1, 0x60, 0x0f, 0xe9, 0x4a, 0x87, 0x2d, 0xc5, 0x16}

// Backend implements platform.Backend with a simulated device.
type Backend struct {
	log *slog.Logger
	// OpenURLFunc opens links with the real OS (optional).
	OpenURLFunc func(string) error
	// Lang is reported as the system language (optional).
	Lang string
	// NotifyFunc shows notifications with the real OS (optional).
	NotifyFunc func(platform.Notification) error
	// DriverDelay is how long a step of the simulated driver setup takes.
	DriverDelay time.Duration

	mu        sync.Mutex
	events    chan<- platform.Event
	scanning  bool
	connected bool
	autostart bool
	bleAddr   string
	dev       *device
	media     *media
	volume    *volume
	sharing   []string
	messages  int
	ringing   bool
	drv       driverSim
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
		drv:       newDriverSim(),

		DriverDelay: 1500 * time.Millisecond,
	}
}

func (b *Backend) Name() string { return "demo" }

func (b *Backend) Caps() platform.Caps {
	c := platform.Caps{AAP: true, BLE: true, Media: true, Volume: true, Balance: true,
		ConnectControl: true, Notifications: true, Autostart: true, Demo: true,
		Announce: true, AnnounceCalls: true, CallControl: true, AudioShare: true, ATT: true}
	// The simulated driver setup (driver.go) can take the control channel away.
	b.mu.Lock()
	d := b.drv
	b.mu.Unlock()
	if !d.works() {
		c.AAP, c.AAPNote = false, "windows"
		if d.installed {
			c.AAPNote = "windows-unsigned"
		}
	}
	return c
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
	b.dev.closeATTSession()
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

// Speak "reads" an announcement aloud (the demo UI speaks it with the
// browser's speech synthesis).
func (b *Backend) Speak(text, lang string) error {
	b.log.Info("demo announcement", "lang", lang, "text", text)
	return nil
}

// AnswerCall answers the simulated call.
func (b *Backend) AnswerCall() error { return b.endCall("answered") }

// DeclineCall declines the simulated call.
func (b *Backend) DeclineCall() error { return b.endCall("declined") }

func (b *Backend) endCall(how string) error {
	b.mu.Lock()
	ringing := b.ringing
	b.ringing = false
	b.mu.Unlock()
	if !ringing {
		return errors.New("demo: no call is ringing")
	}
	b.log.Info("demo call " + how)
	b.emit(platform.AlertEnded{Key: demoCallKey})
	return nil
}

const demoCallKey = "demo-call"

// AudioOutputs lists simulated outputs: the AirPods, the computer's
// speakers and a second pair of headphones.
func (b *Backend) AudioOutputs() ([]platform.AudioOutput, error) {
	outs := []platform.AudioOutput{
		{ID: "demo-speakers", Name: b.demoText("Built-in Speakers", "Встроенные динамики")},
		{ID: "demo-beats", Name: "Beats Studio Pro", Bluetooth: true, Address: "C8:2A:14:00:33:44"},
	}
	b.mu.Lock()
	connected := b.connected
	b.mu.Unlock()
	if connected {
		outs = append([]platform.AudioOutput{{ID: "demo-airpods", Name: b.dev.getName(), Bluetooth: true, Address: Address}}, outs...)
	}
	return outs, nil
}

// Sharing returns the outputs playing together.
func (b *Backend) Sharing() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.sharing...)
}

// StartSharing plays on several outputs at once.
func (b *Backend) StartSharing(ids []string) error {
	if len(ids) < 2 {
		return errors.New("demo: pick two outputs")
	}
	b.mu.Lock()
	b.sharing = append([]string(nil), ids...)
	b.mu.Unlock()
	b.log.Info("demo audio sharing", "outputs", strings.Join(ids, ","))
	return nil
}

// StopSharing plays on the AirPods only again.
func (b *Backend) StopSharing() error {
	b.mu.Lock()
	b.sharing = nil
	b.mu.Unlock()
	return nil
}

// demoText returns the English or Russian sample text.
func (b *Backend) demoText(en, ru string) string {
	if strings.HasPrefix(strings.ToLower(b.SystemLanguage()), "ru") {
		return ru
	}
	return en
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
	case "incoming-call":
		b.mu.Lock()
		b.ringing = true
		b.mu.Unlock()
		b.emit(platform.Alert{Key: demoCallKey, Kind: platform.AlertCall, App: "Phone",
			Title: b.demoText("Alex", "Саша")})
	case "end-call":
		b.mu.Lock()
		b.ringing = false
		b.mu.Unlock()
		b.emit(platform.AlertEnded{Key: demoCallKey})
	case "incoming-message":
		b.mu.Lock()
		b.messages++
		n := b.messages
		b.mu.Unlock()
		b.emit(platform.Alert{Key: "demo-message-" + strconv.Itoa(n), Kind: platform.AlertMessage,
			App: b.demoText("Messages", "Сообщения"), Title: b.demoText("Alex", "Саша"),
			Body: b.demoText("Are we still meeting at six?", "Мы всё ещё встречаемся в шесть?")})
	case "nod", "shake":
		d.mu.Lock()
		s := d.session
		d.mu.Unlock()
		if s == nil {
			return errors.New("demo: the AirPods are not connected")
		}
		s.gesture(action)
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
	controls map[aap.ControlID][4]byte
	eq       aap.CustomEQ
	left     int
	right    int
	caseLvl  int
	caseChg  bool
	leftEar  aap.EarState
	rightEar aap.EarState
	lidCount byte
	session  *session
	// ATT channel (Transparency customization, hearing aid, Loud Sound
	// Reduction).
	att       *attSession
	attValues map[uint16][]byte
}

func newDevice() *device {
	return &device{
		name:  "AirPods Pro",
		mode:  aap.ModeANC,
		cycle: aap.MaskFromModes([]aap.ListeningMode{aap.ModeTransparency, aap.ModeANC, aap.ModeAdaptive}),
		controls: map[aap.ControlID][4]byte{
			aap.CtlConversationAwareness: {aap.On},
			aap.CtlPersonalizedVolume:    {aap.Off},
			aap.CtlOneBudANC:             {aap.Off},
			aap.CtlVolumeSwipe:           {aap.On},
			aap.CtlEarDetection:          {aap.On},
			aap.CtlAdaptiveStrength:      {50},
			aap.CtlPressSpeed:            {0},
			aap.CtlPressHoldDuration:     {0},
			aap.CtlAllowOffOption:        {aap.On},
			aap.CtlMicMode:               {0},
			aap.CtlChimeVolume:           {80},
			aap.CtlVolumeSwipeInterval:   {0},
			aap.CtlInCaseTone:            {aap.On},
			aap.CtlCallManagement:        {0x00, aap.CallPressMutes},
			aap.CtlSleepDetection:        {aap.On},
			aap.CtlDynamicEndOfCharge:    {aap.On},
			aap.CtlHearingAid:            {aap.On, aap.Off},
			aap.CtlHearingAssist:         {aap.Off},
			aap.CtlAmplificationSwipe:    {aap.On},
		},
		eq:        aap.CustomEQ{On: true, Low: 60, Mid: 50, High: 55},
		attValues: demoATTValues(),
		left:      92, right: 87, caseLvl: 64, caseChg: true,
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
	wasInCase := d.inCaseLocked()
	if left != keepEar {
		d.leftEar = left
	}
	if right != keepEar {
		d.rightEar = right
	}
	pkts := [][]byte{earPacket(d.leftEar, d.rightEar)}
	if d.inCaseLocked() != wasInCase {
		pkts = append(pkts, d.batteryPacketLocked(false)) // the case joins or leaves
	}
	d.mu.Unlock()
	for _, p := range pkts {
		d.push(p)
	}
}

// inCaseLocked tells whether an AirPod is in the case.
func (d *device) inCaseLocked() bool {
	return d.leftEar == aap.InCase || d.rightEar == aap.InCase
}

func (d *device) setBattery(l, r int) {
	d.mu.Lock()
	d.left, d.right = l, r
	pkt := d.batteryPacketLocked(false)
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
	pkt := d.batteryPacketLocked(false)
	d.mu.Unlock()
	d.push(pkt)
}

func (d *device) conversation() {
	d.mu.Lock()
	on := d.controls[aap.CtlConversationAwareness][0] == aap.On
	d.mu.Unlock()
	if !on {
		return
	}
	for _, lvl := range []byte{1, 2, 2, 3, 4, 6, 8, 9} {
		d.push([]byte{0x04, 0x00, 0x04, 0x00, 0x4B, 0x00, 0x02, 0x00, 0x01, lvl})
		time.Sleep(900 * time.Millisecond)
	}
}

// batteryPacketLocked reports the battery. Like real AirPods, it has the
// case's level only while an AirPod is in it, and in the report sent on
// connecting.
func (d *device) batteryPacketLocked(connecting bool) []byte {
	st := func(charging bool) byte {
		if charging {
			return byte(aap.BatteryCharging)
		}
		return byte(aap.BatteryDischarging)
	}
	leftChg := d.leftEar == aap.InCase
	rightChg := d.rightEar == aap.InCase
	caseLvl, caseSt := byte(d.caseLvl), st(d.caseChg)
	if !connecting && !d.inCaseLocked() {
		caseLvl, caseSt = 0, byte(aap.BatteryDisconnected)
	}
	return []byte{0x04, 0x00, 0x04, 0x00, 0x04, 0x00, 0x03,
		byte(aap.ComponentRight), 0x01, byte(d.right), st(rightChg), 0x01,
		byte(aap.ComponentLeft), 0x01, byte(d.left), st(leftChg), 0x01,
		byte(aap.ComponentCase), 0x01, caseLvl, caseSt, 0x01}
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
	// Exact levels, encrypted as real AirPods do: broadcasting pod, other
	// pod, case; bit 7 = charging.
	level := func(v int, charging bool) byte {
		if charging {
			return byte(v) | 0x80
		}
		return byte(v)
	}
	plain := make([]byte, aes.BlockSize)
	plain[1], plain[2], plain[3] = level(d.left, flags&0x01 != 0), level(d.right, flags&0x02 != 0), level(d.caseLvl, d.caseChg)
	enc := make([]byte, aes.BlockSize)
	if block, err := aes.NewCipher(demoEncKey); err == nil {
		block.Encrypt(enc, plain)
	}
	return append(msg, enc...)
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
	// A nod or shake mixed into the head tracking stream.
	gestKind  string
	gestStart time.Time
}

// gesture moves the simulated head (only visible while head tracking runs).
func (s *session) gesture(kind string) {
	s.headMu.Lock()
	s.gestKind, s.gestStart = kind, time.Now()
	s.headMu.Unlock()
}

// gestureMotion returns the extra motion of a running nod or shake.
func (s *session) gestureMotion() (h, v float64) {
	s.headMu.Lock()
	kind, start := s.gestKind, s.gestStart
	s.headMu.Unlock()
	x := time.Since(start).Seconds()
	if kind == "" || x > 1.4 {
		return 0, 0
	}
	swing := math.Sin(2 * math.Pi * 2.2 * x)
	if kind == "nod" {
		return 0, 1100 * swing
	}
	return 1200 * swing, 0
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
			d.batteryPacketLocked(true),
			earPacket(d.leftEar, d.rightEar),
			aap.SetListeningMode(d.mode),
			aap.Control(aap.CtlListeningModeCycle, d.cycle),
		}
		for id, v := range d.controls {
			pkts = append(pkts, aap.Control(id, v[:]...))
		}
		if eq, err := aap.SetCustomEQ(d.eq); err == nil {
			pkts = append(pkts, eq) // reports use the same layout
		}
		pkts = append(pkts, d.infoPacketLocked())
		d.mu.Unlock()
		for _, q := range pkts {
			s.push(q)
		}
	case aap.OpProximityKeysReq:
		resp := []byte{0x04, 0x00, 0x04, 0x00, 0x31, 0x00, 0x02, 0x01, 0x00, 0x10, 0x00}
		resp = append(resp, demoIRK...)
		resp = append(resp, 0x04, 0x00, 0x10, 0x00)
		s.push(append(resp, demoEncKey...))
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
			d.controls[cv.ID] = cv.Data
		}
		d.mu.Unlock()
		s.push(aap.Control(cv.ID, cv.Data[:]...))
	case aap.OpCustomEQ:
		eq, err := aap.ParseCustomEQ(pkt.Payload)
		if err != nil {
			return
		}
		d.mu.Lock()
		d.eq = eq
		d.mu.Unlock()
		if p, err := aap.SetCustomEQ(eq); err == nil {
			s.push(p)
		}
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
		// Both requests end with the sample interval: zero stops the stream.
		if n := len(pkt.Payload); n >= 4 && binary.LittleEndian.Uint32(pkt.Payload[n-4:]) != 0 {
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
		var seq uint32
		for {
			select {
			case <-stop:
				return
			case <-s.closed:
				return
			case <-t.C:
				// Orientation as community tools decode it: pitch is the
				// mean of o2 and o3, yaw half their difference.
				x := time.Since(start).Seconds()
				gh, gv := s.gestureMotion()
				yaw := 7000*math.Sin(x*0.7) + 3*gh
				pitch := 2000*math.Sin(x*1.3) + 2*gv
				i16 := func(v float64) int16 { return int16(v) }
				seq++
				s.push(aap.HeadTrackingPacket(seq, aap.HeadTracking{
					Orientation:     [3]int16{i16(19000 + 300*math.Sin(x*0.9)), i16(pitch + yaw), i16(pitch - yaw)},
					HorizontalAccel: i16(300*math.Sin(x*2) + gh),
					VerticalAccel:   i16(200*math.Cos(x*2) + gv),
				}))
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
