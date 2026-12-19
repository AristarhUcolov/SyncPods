// Package status reports what a running SyncPods sees in one line, for status
// bars such as waybar, polybar or i3blocks, and for scripts:
//
//	syncpods -status [-format text|json|waybar] [-follow]
//
// It asks the running app through its local server, the way a second launch
// does, so it needs no Bluetooth access of its own.
package status

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
	"github.com/AristarhUcolov/SyncPods/internal/instance"
)

// Formats are the accepted values of -format.
var Formats = []string{"text", "json", "waybar"}

// ValidFormat reports whether f is one of Formats.
func ValidFormat(f string) bool {
	for _, v := range Formats {
		if v == f {
			return true
		}
	}
	return false
}

// Part is the battery of one component.
type Part struct {
	Level    int  `json:"level"`
	Charging bool `json:"charging"`
}

// Reading is one look at the app. The JSON format prints it as it is.
type Reading struct {
	// Running is false when SyncPods isn't running (or doesn't answer).
	Running   bool   `json:"running"`
	Connected bool   `json:"connected"`
	Nearby    bool   `json:"nearby"`
	Name      string `json:"name,omitempty"`
	Model     string `json:"model,omitempty"`
	Left      *Part  `json:"left,omitempty"`
	Right     *Part  `json:"right,omitempty"`
	Case      *Part  `json:"case,omitempty"`
	Single    *Part  `json:"single,omitempty"`
	// Percentage is the lowest level of the parts you wear (AirPods or the
	// single battery of headphones), for icons and alerts.
	Percentage *int `json:"percentage,omitempty"`
	// Low is true when Percentage is at or below the alert level from
	// Settings, Charging when a part you wear is charging.
	Low      bool `json:"low"`
	Charging bool `json:"charging"`
	// InEar is how many AirPods are in your ears, when known.
	InEar *int `json:"inEar,omitempty"`
	// Noise is the listening mode: off, anc, transparency or adaptive.
	Noise string `json:"noise,omitempty"`
	// TimeLeft is about how many minutes are left at the usual pace.
	TimeLeft int `json:"timeLeft,omitempty"`
	// Text is the line the text format prints, in the app's language.
	Text string `json:"text"`

	lang string
}

// FromState turns the app's state into a Reading.
func FromState(st *core.State) Reading {
	r := Reading{Running: true, lang: st.Language}
	if r.lang == "" {
		r.lang = i18n.Fallback
	}
	d := st.Device
	if d == nil {
		return r
	}
	r.Connected, r.Nearby = d.Connected, d.Nearby
	r.Name, r.Model = d.Name, d.Model.Name
	part := func(p core.BatteryPart) *Part {
		if !p.Available {
			return nil
		}
		return &Part{Level: p.Level, Charging: p.Charging}
	}
	b := d.Battery
	r.Left, r.Right, r.Case, r.Single = part(b.Left), part(b.Right), part(b.Case), part(b.Single)
	for _, p := range []*Part{r.Left, r.Right, r.Single} {
		if p == nil {
			continue
		}
		if r.Percentage == nil || p.Level < *r.Percentage {
			v := p.Level
			r.Percentage = &v
		}
		r.Charging = r.Charging || p.Charging
	}
	if r.Percentage != nil && st.Settings.LowBattery {
		r.Low = *r.Percentage <= st.Settings.LowBatteryLevel && !r.Charging
	}
	if d.Ear.Known {
		n := d.Ear.Count
		r.InEar = &n
	}
	r.Noise = d.Controls.ListeningMode
	if tl := d.TimeLeft; tl != nil {
		for _, m := range []int{tl.Left, tl.Right, tl.Single} {
			if m > 0 && (r.TimeLeft == 0 || m < r.TimeLeft) {
				r.TimeLeft = m
			}
		}
	}
	if r.Connected {
		r.Text = core.BatteryLine(r.lang, b, d.Model)
	}
	return r
}

// state names the situation: connected, nearby (seen but not connected),
// disconnected or offline (SyncPods isn't running).
func (r Reading) state() string {
	switch {
	case !r.Running:
		return "offline"
	case r.Connected:
		return "connected"
	case r.Nearby:
		return "nearby"
	}
	return "disconnected"
}

// Duration formats minutes as "5 h 25 min".
func Duration(lang string, min int) string {
	h, m := strconv.Itoa(min/60), strconv.Itoa(min%60)
	switch {
	case min < 60:
		return i18n.T(lang, "time.m", "m", m)
	case min%60 == 0:
		return i18n.T(lang, "time.h", "h", h)
	}
	return i18n.T(lang, "time.hm", "h", h, "m", m)
}

// tooltip describes the reading in a few lines, for the waybar tooltip.
func (r Reading) tooltip() string {
	lang := r.lang
	switch r.state() {
	case "offline":
		return i18n.T(lang, "status.offline")
	case "disconnected", "nearby":
		if r.Name == "" {
			return i18n.T(lang, "status.none")
		}
		return i18n.T(lang, "status.disconnected", "name", r.Name)
	}
	lines := []string{r.Name}
	if r.Model != "" && r.Model != r.Name {
		lines = append(lines, r.Model)
	}
	add := func(key string, p *Part) {
		if p == nil {
			return
		}
		s := fmt.Sprintf("%s: %d%%", i18n.T(lang, "part."+key), p.Level)
		if p.Charging {
			s += ", " + i18n.T(lang, "history.charging")
		}
		lines = append(lines, s)
	}
	add("single", r.Single)
	add("left", r.Left)
	add("right", r.Right)
	add("case", r.Case)
	if r.Noise != "" {
		lines = append(lines, i18n.T(lang, "status.noise", "mode", i18n.T(lang, "mode."+r.Noise)))
	}
	if r.TimeLeft > 0 {
		lines = append(lines, i18n.T(lang, "status.timeLeft", "time", Duration(lang, r.TimeLeft)))
	}
	return strings.Join(lines, "\n")
}

// Render prints the reading in a format: the text format is empty unless
// AirPods are connected, so a bar hides it; json is the Reading itself;
// waybar is the JSON a waybar custom module reads with "return-type": "json".
func Render(r Reading, format string) string {
	switch format {
	case "json":
		b, _ := json.Marshal(r)
		return string(b)
	case "waybar":
		class := []string{r.state()}
		if r.Charging {
			class = append(class, "charging")
		}
		if r.Low {
			class = append(class, "low")
		}
		if r.Connected && r.Noise != "" {
			class = append(class, r.Noise)
		}
		out := struct {
			Text       string   `json:"text"`
			Alt        string   `json:"alt"`
			Tooltip    string   `json:"tooltip"`
			Class      []string `json:"class"`
			Percentage *int     `json:"percentage,omitempty"`
		}{r.Text, r.state(), r.tooltip(), class, nil}
		if r.Connected {
			out.Percentage = r.Percentage
		}
		b, _ := json.Marshal(out)
		return string(b)
	}
	return r.Text
}

// ---------------------------------------------------------------------------
// Talking to the app

// client is for single requests; the event stream uses streamClient, which
// has no overall timeout.
var (
	client       = &http.Client{Timeout: 3 * time.Second}
	streamClient = &http.Client{}
)

func get(ctx context.Context, c *http.Client, info instance.Info, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-SyncPods-Token", info.Token)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("SyncPods answered %s", resp.Status)
	}
	return resp, nil
}

// offline is the Reading while SyncPods isn't running, in the language of
// its settings or else of the system.
func offline(dir string) Reading {
	var s struct {
		Language string `json:"language"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	sys := ""
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if sys = os.Getenv(k); sys != "" {
			break
		}
	}
	return Reading{lang: i18n.Resolve(s.Language, sys)}
}

// Read asks the SyncPods running with settings in dir for its state; the
// Reading isn't Running when there's none.
func Read(ctx context.Context, dir string) Reading {
	info, ok := instance.Running(dir)
	if !ok {
		return offline(dir)
	}
	resp, err := get(ctx, client, info, "/api/state")
	if err != nil {
		return offline(dir)
	}
	defer resp.Body.Close()
	var st core.State
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return offline(dir)
	}
	return FromState(&st)
}

// streamIdle is how long the event stream may stay silent; the app sends a
// heartbeat every 15 seconds.
const streamIdle = 40 * time.Second

// stream calls fn with every state the app sends until the stream ends.
func stream(ctx context.Context, info instance.Info, fn func(*core.State) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Passive: a status bar mustn't keep the app polling as an open window does.
	resp, err := get(ctx, streamClient, info, "/api/events?passive=1")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	idle := time.AfterFunc(streamIdle, cancel)
	defer idle.Stop()
	br := bufio.NewReaderSize(resp.Body, 64<<10)
	event := ""
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return err
		}
		idle.Reset(streamIdle)
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			event = ""
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(line[len("event:"):])
		case strings.HasPrefix(line, "data:") && event == "state":
			var st core.State
			if err := json.Unmarshal([]byte(strings.TrimSpace(line[len("data:"):])), &st); err != nil {
				continue
			}
			if err := fn(&st); err != nil {
				return writeError{err}
			}
		}
	}
}

// writeError marks a failure to print, which ends Run: nobody is reading.
type writeError struct{ error }

// retryEvery is how often Follow looks for the app while it isn't running.
var retryEvery = 3 * time.Second

// Run prints the status once, or with follow a new line whenever it changes
// (until ctx ends), including when SyncPods quits or starts again.
func Run(ctx context.Context, dir, format string, follow bool, w io.Writer) error {
	if !follow {
		_, err := fmt.Fprintln(w, Render(Read(ctx, dir), format))
		return err
	}
	last := ""
	printed := false
	emit := func(r Reading) error {
		line := Render(r, format)
		if printed && line == last {
			return nil
		}
		last, printed = line, true
		_, err := fmt.Fprintln(w, line)
		return err
	}
	for {
		if info, ok := instance.Running(dir); ok {
			err := stream(ctx, info, func(st *core.State) error { return emit(FromState(st)) })
			var we writeError
			if errors.As(err, &we) {
				return we.error
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if err := emit(offline(dir)); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retryEvery):
		}
	}
}
