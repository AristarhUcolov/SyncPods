package status

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/instance"
	"github.com/AristarhUcolov/SyncPods/internal/models"
)

func testState(left int) *core.State {
	st := &core.State{Language: "en"}
	st.Settings.LowBattery = true
	st.Settings.LowBatteryLevel = 45
	st.Device = &core.Device{
		Name:      "AirPods Pro",
		Connected: true,
		Model:     models.Model{Name: "AirPods Pro 2"},
		Battery: core.Battery{
			Left:   core.BatteryPart{Level: left, Available: true},
			Right:  core.BatteryPart{Level: 40, Available: true},
			Case:   core.BatteryPart{Level: 80, Charging: true, Available: true},
			Single: core.BatteryPart{Level: -1},
		},
		Ear:      core.Ear{Known: true, Sided: true, Left: core.EarIn, Right: core.EarIn, Count: 2},
		Controls: core.Controls{ListeningMode: "transparency"},
		TimeLeft: &core.TimeLeft{Left: 125, Right: 90},
	}
	return st
}

func TestRender(t *testing.T) {
	r := FromState(testState(50))
	if got, want := Render(r, "text"), "L 50% · R 40% · Case 80% ⚡"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}

	var j struct {
		Running, Connected, Low, Charging bool
		Percentage, InEar, TimeLeft       int
		Noise                             string
		Case                              *Part
	}
	if err := json.Unmarshal([]byte(Render(r, "json")), &j); err != nil {
		t.Fatal(err)
	}
	if !j.Running || !j.Connected || j.Percentage != 40 || !j.Low || j.Charging || j.InEar != 2 ||
		j.TimeLeft != 90 || j.Noise != "transparency" || j.Case == nil || !j.Case.Charging {
		t.Errorf("json = %+v", j)
	}

	var w struct {
		Text, Alt, Tooltip string
		Class              []string
		Percentage         *int
	}
	if err := json.Unmarshal([]byte(Render(r, "waybar")), &w); err != nil {
		t.Fatal(err)
	}
	if w.Alt != "connected" || strings.Join(w.Class, " ") != "connected low transparency" || w.Percentage == nil || *w.Percentage != 40 {
		t.Errorf("waybar = %+v", w)
	}
	wantTip := "AirPods Pro\nAirPods Pro 2\nLeft: 50%\nRight: 40%\nCase: 80%, charging\nNoise control: Transparency\nAbout 1 h 30 min left"
	if w.Tooltip != wantTip {
		t.Errorf("tooltip = %q, want %q", w.Tooltip, wantTip)
	}
}

func TestRenderDisconnected(t *testing.T) {
	st := testState(50)
	st.Device.Connected = false
	st.Language = "ru"
	r := FromState(st)
	if got := Render(r, "text"); got != "" {
		t.Errorf("text = %q, want empty so a bar hides it", got)
	}
	out := Render(r, "waybar")
	if !strings.Contains(out, `"alt":"disconnected"`) || !strings.Contains(out, "AirPods Pro: не подключены") || strings.Contains(out, "percentage") {
		t.Errorf("waybar = %s", out)
	}

	off := Render(offline(t.TempDir()), "waybar")
	if !strings.Contains(off, `"alt":"offline"`) || !strings.Contains(off, `"text":""`) {
		t.Errorf("offline = %s", off)
	}
}

func TestDuration(t *testing.T) {
	for _, c := range []struct {
		lang string
		min  int
		want string
	}{
		{"en", 45, "45 min"}, {"en", 60, "1 h"}, {"en", 125, "2 h 5 min"}, {"ru", 125, "2 ч 5 мин"},
	} {
		if got := Duration(c.lang, c.min); got != c.want {
			t.Errorf("Duration(%s, %d) = %q, want %q", c.lang, c.min, got, c.want)
		}
	}
}

// TestFollow runs the follow mode against a fake SyncPods: one line per
// change, nothing for a repeated state, and the offline line once the app
// goes away.
func TestFollow(t *testing.T) {
	const token = "secret"
	passive := make(chan bool, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-SyncPods-Token") != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/ping":
			fmt.Fprint(w, `{"ok":true}`)
		case "/api/events":
			select {
			case passive <- r.URL.Query().Get("passive") == "1":
			default:
			}
			w.Header().Set("Content-Type", "text/event-stream")
			for _, left := range []int{50, 50, 49} {
				b, _ := json.Marshal(testState(left))
				fmt.Fprintf(w, ": ping\n\nevent: state\ndata: %s\n\n", b)
				w.(http.Flusher).Flush()
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	if err := instance.Write(dir, instance.Info{Port: port, Token: token, PID: os.Getpid() + 1}); err != nil {
		t.Fatal(err)
	}
	old := retryEvery
	retryEvery = 20 * time.Millisecond
	defer func() { retryEvery = old }()

	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, dir, "json", true, pw); pw.Close() }()

	lines := bufio.NewScanner(pr)
	next := func() Reading {
		t.Helper()
		if !lines.Scan() {
			t.Fatalf("no more lines: %v", lines.Err())
		}
		var r Reading
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			t.Fatalf("%s: %v", lines.Text(), err)
		}
		return r
	}
	if r := next(); !r.Running || r.Left == nil || r.Left.Level != 50 {
		t.Errorf("first line = %+v", r)
	}
	if r := next(); r.Left == nil || r.Left.Level != 49 {
		t.Errorf("second line = %+v, want the change to 49%% (and no repeat of 50%%)", r)
	}
	if r := next(); r.Running {
		t.Errorf("third line = %+v, want offline after the stream ended", r)
	}
	if !<-passive {
		t.Error("the event stream wasn't passive")
	}
	cancel()
	go io.Copy(io.Discard, pr) // let Run finish a line it may be printing
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't stop")
	}
}
