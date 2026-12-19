package mobile

import (
	"context"
	"encoding/json"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
)

// status is what the ongoing notification and the home screen widget show
// (see Host.UpdateStatus).
type status struct {
	// Device: AirPods are selected (connected, nearby or remembered).
	Device    bool `json:"device"`
	Connected bool `json:"connected"`
	// Title is the AirPods' name, or "No AirPods".
	Title string `json:"title"`
	// Text is the battery summary, "Not connected", or "" without AirPods.
	Text  string       `json:"text"`
	Parts []statusPart `json:"parts"`
	// Noise is set while the AirPods take noise control commands: the
	// notification's buttons and the Quick Settings tile switch modes.
	Noise *statusNoise `json:"noise,omitempty"`
}

type statusPart struct {
	Label    string `json:"label"`
	Level    int    `json:"level"`
	Charging bool   `json:"charging"`
}

type statusNoise struct {
	// Mode is the current listening mode, "" until the AirPods report it.
	Mode  string       `json:"mode"`
	Modes []statusMode `json:"modes"`
}

// statusMode is a listening mode for SetNoiseMode, with its name.
type statusMode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// noiseModes lists the listening modes the AirPods offer, in the order of
// the Noise Control page. Off only once the AirPods allow it (an option on
// newer firmware), as on the iPhone.
func noiseModes(d *core.Device) []string {
	c := d.Model.Caps
	var modes []string
	if a := d.Controls.AllowOff; a != nil && *a {
		modes = append(modes, "off")
	}
	if c.Transparency {
		modes = append(modes, "transparency")
	}
	if c.Adaptive {
		modes = append(modes, "adaptive")
	}
	if c.ANC {
		modes = append(modes, "anc")
	}
	return modes
}

// buildStatus mirrors the tray: battery levels while the AirPods are
// connected or nearby.
func buildStatus(st core.State, summary string) status {
	tr := func(key string) string { return i18n.T(st.Language, key) }
	d := st.Device
	if d == nil {
		return status{Title: tr("tray.noDevice"), Parts: []statusPart{}}
	}
	s := status{Device: true, Connected: d.Connected, Title: d.Name, Parts: []statusPart{}}
	if s.Title == "" {
		s.Title = d.Model.Name
	}
	if !d.Connected && !d.Nearby {
		s.Text = tr("tray.notConnected")
		return s
	}
	s.Text = summary
	add := func(key string, p core.BatteryPart) {
		if p.Available {
			s.Parts = append(s.Parts, statusPart{Label: tr("part." + key), Level: p.Level, Charging: p.Charging})
		}
	}
	b := d.Battery
	if d.Model.Caps.SingleBattery || b.Single.Available {
		add("single", b.Single)
	}
	add("left", b.Left)
	add("right", b.Right)
	add("case", b.Case)
	if modes := noiseModes(d); d.Connected && d.AAP == core.AAPConnected && len(modes) >= 2 {
		s.Noise = &statusNoise{Mode: d.Controls.ListeningMode, Modes: []statusMode{}}
		for _, m := range modes {
			s.Noise.Modes = append(s.Noise.Modes, statusMode{ID: m, Label: tr("mode." + m)})
		}
	}
	return s
}

// reportStatus sends the status to the host whenever it changes, until ctx
// ends. It is a passive subscriber: it doesn't count as an open window.
func reportStatus(ctx context.Context, eng *core.Engine, host Host) {
	sub := eng.SubscribePassive()
	defer eng.Unsubscribe(sub)
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Messages:
		case <-sub.State:
			b, err := json.Marshal(buildStatus(eng.State(), eng.BatterySummary()))
			if err != nil || string(b) == last {
				continue
			}
			last = string(b)
			host.UpdateStatus(last)
		}
	}
}
