package core

import (
	"context"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/att"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// attSession is the ATT channel to the current AirPods. The parsed values
// are kept whole so that writes carry the fields SyncPods doesn't show
// (the Transparency EQ, own-voice amplification, unknown bytes).
type attSession struct {
	addr   string
	cancel context.CancelFunc
	client *att.Client
	tr     *att.Transparency
	ha     *att.HearingAid
}

// startATTLocked opens the ATT channel once AAP works, when the system can
// (Linux with Apple's Device ID) and the AirPods have Transparency.
func (e *Engine) startATTLocked() {
	opener, ok := e.backend.(platform.ATTOpener)
	d := e.dev
	if !ok || !e.caps.ATT || e.caps.ATTSetup != "" || d == nil || !d.Connected || d.AAP != AAPConnected ||
		!d.Model.Caps.Transparency {
		return
	}
	if e.attS != nil && e.attS.addr == d.Address {
		return
	}
	e.stopATTLocked()
	ctx, cancel := context.WithCancel(e.ctx)
	s := &attSession{addr: d.Address, cancel: cancel}
	e.attS = s
	go e.runATT(ctx, opener, s)
}

func (e *Engine) stopATTLocked() {
	if e.attS == nil {
		return
	}
	e.attS.cancel()
	e.endATTLocked(e.attS)
}

// endATTLocked forgets session s and the settings read through it.
func (e *Engine) endATTLocked(s *attSession) {
	if e.attS != s {
		return
	}
	e.attS = nil
	if e.dev != nil {
		e.dev.Transparency, e.dev.HearingAidSettings, e.dev.LoudSoundReduction = nil, nil, nil
	}
}

func (e *Engine) runATT(ctx context.Context, opener platform.ATTOpener, s *attSession) {
	defer func() {
		e.mu.Lock()
		e.endATTLocked(s)
		e.mu.Unlock()
		e.changed()
	}()
	var t aap.Transport
	for attempt := 1; ; attempt++ {
		var err error
		if t, err = opener.OpenATT(ctx, s.addr); err == nil {
			break
		}
		e.log.Info("ATT channel unavailable", "address", s.addr, "attempt", attempt, "err", err)
		if attempt == 3 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(attempt) * 3 * time.Second):
		}
	}
	c := att.NewClient(t, func(h uint16, v []byte) { e.onATTValue(s, h, v) })
	go func() { _ = c.Run() }()
	defer c.Close()
	e.mu.Lock()
	if e.attS != s {
		e.mu.Unlock()
		return
	}
	s.client = c
	e.mu.Unlock()
	e.log.Info("ATT channel open", "address", s.addr)

	for _, h := range []uint16{att.HandleTransparency, att.HandleLoudSoundReduction, att.HandleHearingAid} {
		v, err := c.Read(ctx, h)
		if err != nil {
			e.log.Info("ATT read failed", "handle", h, "err", err)
			continue
		}
		e.onATTValue(s, h, v)
	}
	for _, h := range []uint16{att.HandleTransparency, att.HandleHearingAid} {
		if err := c.Subscribe(ctx, h); err != nil {
			e.log.Debug("ATT subscribe failed", "handle", h, "err", err)
		}
	}
	select {
	case <-c.Done():
	case <-ctx.Done():
	}
	e.log.Info("ATT channel closed", "address", s.addr)
}

// onATTValue takes a value read, notified or just written.
func (e *Engine) onATTValue(s *attSession, h uint16, v []byte) {
	e.mu.Lock()
	if e.attS != s || e.dev == nil {
		e.mu.Unlock()
		return
	}
	switch h {
	case att.HandleTransparency:
		if t, err := att.ParseTransparency(v); err == nil {
			s.tr = &t
			e.dev.Transparency = &TransparencyView{Enabled: t.Enabled, Adjustments: adjustmentsOf(t.Left, t.Right)}
		}
	case att.HandleHearingAid:
		if ha, err := att.ParseHearingAid(v); err == nil {
			s.ha = &ha
			view := HearingAidView{Adjustments: adjustmentsOf(ha.Left, ha.Right), OwnVoice: float64(ha.OwnVoice)}
			for i := range view.Left {
				view.Left[i], view.Right[i] = float64(ha.Left.EQ[i]), float64(ha.Right.EQ[i])
			}
			e.dev.HearingAidSettings = &view
		}
	case att.HandleLoudSoundReduction:
		if on, err := att.ParseLoudSoundReduction(v); err == nil {
			e.dev.LoudSoundReduction = ptr(on)
		}
	}
	e.mu.Unlock()
	e.changed()
}

// adjustmentsOf folds both ears into Apple's sliders: amplification is the
// average, balance the difference.
func adjustmentsOf(l, r att.Ear) Adjustments {
	return Adjustments{
		Amplification:     clampF(float64(l.Amplification+r.Amplification)/2, -1, 1),
		Balance:           clampF(float64(r.Amplification-l.Amplification), -1, 1),
		Tone:              clampF(float64(l.Tone), -1, 1),
		NoiseReduction:    clampF(float64(l.NoiseReduction), 0, 1),
		ConversationBoost: l.ConversationBoost,
	}
}

// applyTo spreads the sliders over both ears; adjustmentsOf reads the same
// values back.
func (a Adjustments) applyTo(l, r *att.Ear) {
	l.Amplification = float32(a.Amplification - a.Balance/2)
	r.Amplification = float32(a.Amplification + a.Balance/2)
	l.Tone, r.Tone = float32(a.Tone), float32(a.Tone)
	l.NoiseReduction, r.NoiseReduction = float32(a.NoiseReduction), float32(a.NoiseReduction)
	l.ConversationBoost, r.ConversationBoost = a.ConversationBoost, a.ConversationBoost
}

func (a Adjustments) valid() bool {
	in := func(v, lo, hi float64) bool { return v >= lo && v <= hi }
	return in(a.Amplification, -1, 1) && in(a.Balance, -1, 1) && in(a.Tone, -1, 1) && in(a.NoiseReduction, 0, 1)
}

func clampF(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

// attWrite runs a read-modify-write on the current ATT session: edit
// changes a copy of the session and returns the value to write.
func (e *Engine) attWrite(ctx context.Context, h uint16, edit func(s *attSession) ([]byte, error)) error {
	e.attMu.Lock()
	defer e.attMu.Unlock()
	e.mu.Lock()
	s := e.attS
	if s == nil || s.client == nil {
		e.mu.Unlock()
		return cmdErr("no-control", "the AirPods' ATT channel isn't open")
	}
	v, err := edit(s)
	c := s.client
	e.mu.Unlock()
	if err != nil {
		return err
	}
	if err := c.Write(ctx, h, v); err != nil {
		return cmdErr("send-failed", "%v", err)
	}
	e.onATTValue(s, h, v)
	return nil
}

func (e *Engine) setTransparency(ctx context.Context, v TransparencyView) error {
	if !v.Adjustments.valid() {
		return cmdErr("invalid", "transparency values out of range")
	}
	return e.attWrite(ctx, att.HandleTransparency, func(s *attSession) ([]byte, error) {
		if s.tr == nil {
			return nil, cmdErr("no-control", "Transparency customization wasn't read")
		}
		t := *s.tr
		t.Enabled = v.Enabled
		v.Adjustments.applyTo(&t.Left, &t.Right)
		return t.Encode(), nil
	})
}

func (e *Engine) setLoudSoundReduction(ctx context.Context, on bool) error {
	return e.attWrite(ctx, att.HandleLoudSoundReduction, func(*attSession) ([]byte, error) {
		return att.EncodeLoudSoundReduction(on), nil
	})
}

func (e *Engine) setHearingAidSettings(ctx context.Context, v HearingAidView) error {
	ok := v.Adjustments.valid() && v.OwnVoice >= -1 && v.OwnVoice <= 1
	for i := range v.Left {
		for _, x := range []float64{v.Left[i], v.Right[i]} {
			ok = ok && x >= -10 && x <= att.MaxHearingLoss
		}
	}
	if !ok {
		return cmdErr("invalid", "hearing aid values out of range")
	}
	return e.attWrite(ctx, att.HandleHearingAid, func(s *attSession) ([]byte, error) {
		if s.ha == nil {
			return nil, cmdErr("no-control", "the hearing aid settings weren't read")
		}
		ha := *s.ha
		v.Adjustments.applyTo(&ha.Left, &ha.Right)
		ha.OwnVoice = float32(v.OwnVoice)
		for i := range v.Left {
			ha.Left.EQ[i], ha.Right.EQ[i] = float32(v.Left[i]), float32(v.Right[i])
		}
		return ha.Encode(), nil
	})
}

// setHearingAid turns the hearing aid on or off. Like on an iPhone, turning
// it on ends customized Transparency.
func (e *Engine) setHearingAid(ctx context.Context, on bool) error {
	for _, p := range aap.SetHearingAid(on) {
		if err := e.sendRaw(p); err != nil {
			return err
		}
	}
	e.mu.Lock()
	if e.dev != nil {
		e.dev.Controls.HearingAid, e.dev.Controls.HearingAssist = ptr(on), ptr(on)
	}
	customized := e.attS != nil && e.attS.tr != nil && e.attS.tr.Enabled
	view := TransparencyView{}
	if customized && e.dev != nil && e.dev.Transparency != nil {
		view = *e.dev.Transparency
	}
	e.mu.Unlock()
	e.changed()
	if on && customized {
		view.Enabled = false
		if err := e.setTransparency(ctx, view); err != nil {
			e.log.Warn("turning off customized Transparency failed", "err", err)
		}
	}
	return nil
}
