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
}

type statusPart struct {
	Label    string `json:"label"`
	Level    int    `json:"level"`
	Charging bool   `json:"charging"`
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
