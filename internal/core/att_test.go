package core

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/AristarhUcolov/SyncPods/internal/att"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

func TestATTWithDemoDevice(t *testing.T) {
	eng := NewEngine(demo.New(nil), NewSettingsStore(""), nil, "test")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go eng.Run(ctx)

	dev := func() *Device { return eng.State().Device }
	waitFor(t, "ATT values", func() bool {
		d := dev()
		return d != nil && d.Transparency != nil && d.HearingAidSettings != nil && d.LoudSoundReduction != nil
	})
	d := dev()
	// The demo keeps left 0.1 and right 0.3: amplification 0.2, balance 0.2.
	if tr := d.Transparency; !tr.Enabled || !near(tr.Amplification, 0.2) || !near(tr.Balance, 0.2) || !near(tr.Tone, 0.2) || !near(tr.NoiseReduction, 0.3) {
		t.Errorf("transparency = %+v", *tr)
	}
	if ha := d.HearingAidSettings; ha.Left[0] != 15 || ha.Right[7] != 45 || !near(ha.OwnVoice, 0.5) {
		t.Errorf("hearing aid = %+v", *ha)
	}
	if !*d.LoudSoundReduction {
		t.Error("loud sound reduction should be on")
	}
	if c := d.Controls; c.HearingAid == nil || *c.HearingAid || c.AmplificationSwipe == nil || !*c.AmplificationSwipe {
		t.Errorf("hearing aid controls = %v %v", c.HearingAid, c.AmplificationSwipe)
	}

	cmd := func(name, args string) error { return eng.Command(ctx, name, json.RawMessage(args)) }
	if err := cmd("setTransparency", `{"enabled":true,"amplification":-0.4,"balance":0.6,"tone":-1,"noiseReduction":1,"conversationBoost":true}`); err != nil {
		t.Fatal(err)
	}
	tr := dev().Transparency
	if !near(tr.Amplification, -0.4) || !near(tr.Balance, 0.6) || tr.Tone != -1 || tr.NoiseReduction != 1 || !tr.ConversationBoost {
		t.Errorf("after write = %+v", *tr)
	}
	// The value written keeps both ears apart and the own-voice field.
	eng.mu.Lock()
	written := *eng.attS.tr
	eng.mu.Unlock()
	if !near(float64(written.Left.Amplification), -0.7) || !near(float64(written.Right.Amplification), -0.1) || written.OwnVoice == nil {
		t.Errorf("ears = %+v / %+v", written.Left, written.Right)
	}

	if err := cmd("setLoudSoundReduction", `{"on":false}`); err != nil || *dev().LoudSoundReduction {
		t.Errorf("loud sound reduction: %v", err)
	}
	left := `[20,25,30,35,40,45,50,55]`
	if err := cmd("setHearingAidSettings", `{"amplification":0.5,"balance":0,"tone":0,"noiseReduction":0.2,"conversationBoost":false,"ownVoice":0.5,"left":`+left+`,"right":`+left+`}`); err != nil {
		t.Fatal(err)
	}
	if ha := dev().HearingAidSettings; ha.Left[7] != 55 || !near(ha.Amplification, 0.5) {
		t.Errorf("hearing aid after write = %+v", *ha)
	}

	// Turning the hearing aid on ends customized Transparency.
	if err := cmd("setHearingAid", `{"on":true}`); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "hearing aid on", func() bool {
		d := dev()
		return d.Controls.HearingAid != nil && *d.Controls.HearingAid && d.Transparency != nil && !d.Transparency.Enabled
	})

	for _, bad := range []struct{ name, args string }{
		{"setTransparency", `{"amplification":2}`},
		{"setTransparency", `{"noiseReduction":-0.1}`},
		{"setHearingAidSettings", `{"left":[200,0,0,0,0,0,0,0]}`},
		{"setHearingAidSettings", `{"ownVoice":3}`},
	} {
		if err := cmd(bad.name, bad.args); ErrorCode(err) != "invalid" {
			t.Errorf("%s %s: %v", bad.name, bad.args, err)
		}
	}

	// Disconnecting closes ATT and forgets its values.
	if err := cmd("disconnect", `{"address":"`+demo.Address+`"}`); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "ATT closed", func() bool {
		d := dev()
		return d.Transparency == nil && d.HearingAidSettings == nil && d.LoudSoundReduction == nil
	})
	if err := cmd("setLoudSoundReduction", `{"on":true}`); ErrorCode(err) != "no-control" {
		t.Errorf("write without ATT: %v", err)
	}
}

func TestAdjustmentsRoundTrip(t *testing.T) {
	for _, a := range []Adjustments{
		{Amplification: 0.2, Balance: 0.4, Tone: -0.5, NoiseReduction: 0.25, ConversationBoost: true},
		{Amplification: -1, Balance: -1},
		{Amplification: 1, Balance: 1, Tone: 1, NoiseReduction: 1},
	} {
		var l, r att.Ear
		a.applyTo(&l, &r)
		got := adjustmentsOf(l, r)
		if !near(got.Amplification, a.Amplification) || !near(got.Balance, a.Balance) || got.Tone != a.Tone ||
			got.NoiseReduction != a.NoiseReduction || got.ConversationBoost != a.ConversationBoost {
			t.Errorf("%+v -> %+v", a, got)
		}
	}
}
