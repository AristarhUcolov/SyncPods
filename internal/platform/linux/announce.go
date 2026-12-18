//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// announcer reads messages aloud. While announcements are on it watches the
// notifications that apps send on the session bus (as a D-Bus monitor; the
// notifications are not changed or delayed) and speaks with
// speech-dispatcher (spd-say) or eSpeak NG.
type announcer struct {
	log   *slog.Logger
	tool  string // path of spd-say, espeak-ng or espeak; "" if none
	kind  string // its name
	emit  func(platform.Event)
	queue chan speech

	mu     sync.Mutex
	cancel context.CancelFunc // stops the running monitor
}

type speech struct{ text, lang string }

func newAnnouncer(log *slog.Logger, emit func(platform.Event)) *announcer {
	a := &announcer{log: log, emit: emit, queue: make(chan speech, 8)}
	for _, name := range []string{"spd-say", "espeak-ng", "espeak"} {
		if p, err := exec.LookPath(name); err == nil {
			a.tool, a.kind = p, name
			break
		}
	}
	go func() {
		for s := range a.queue {
			if err := a.say(s); err != nil {
				a.log.Warn("speech failed", "err", err)
			}
		}
	}()
	return a
}

func (a *announcer) available() bool { return a.tool != "" }

// speak queues text; announcements are spoken one after another.
func (a *announcer) speak(text, lang string) error {
	if a.tool == "" {
		return errors.New("no speech engine: install speech-dispatcher or espeak-ng")
	}
	select {
	case a.queue <- speech{text: text, lang: lang}:
		return nil
	default:
		return errors.New("too many announcements queued")
	}
}

func (a *announcer) say(s speech) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var cmd *exec.Cmd
	if a.kind == "spd-say" {
		// -w: wait until spoken, so that announcements never overlap.
		cmd = exec.CommandContext(ctx, a.tool, "-w", "-l", s.lang, "-P", "message", "-N", "SyncPods", "--", s.text)
	} else {
		cmd = exec.CommandContext(ctx, a.tool, "-v", s.lang, "--stdin")
		cmd.Stdin = strings.NewReader(s.text)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v: %s", a.kind, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// watch starts or stops watching notifications.
func (a *announcer) watch(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case on && a.cancel == nil && a.tool != "":
		ctx, cancel := context.WithCancel(context.Background())
		a.cancel = cancel
		go a.monitorLoop(ctx)
	case !on && a.cancel != nil:
		a.cancel()
		a.cancel = nil
	}
}

func (a *announcer) monitorLoop(ctx context.Context) {
	delay := 5 * time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := a.monitor(ctx)
		if ctx.Err() != nil {
			return
		}
		a.log.Warn("notification monitor stopped", "err", err, "retry", delay)
		if time.Since(start) > time.Minute {
			delay = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
	}
}

// monitor becomes a monitor of Notify calls on a private session bus
// connection and reports the notifications worth reading aloud.
func (a *announcer) monitor(ctx context.Context) error {
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.Auth(nil); err != nil {
		return err
	}
	if err := conn.Hello(); err != nil {
		return err
	}
	rule := "type='method_call',interface='" + notifyService + "',member='Notify'"
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.Monitoring.BecomeMonitor", 0,
		[]string{rule}, uint32(0)).Err; err != nil {
		return fmt.Errorf("watching notifications: %w", err)
	}
	ch := make(chan *dbus.Message, 64)
	conn.Eavesdrop(ch)
	a.log.Info("watching notifications to announce them")
	alive := time.NewTicker(30 * time.Second)
	defer alive.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-alive.C:
			if !conn.Connected() {
				return errors.New("session bus connection lost")
			}
		case m, ok := <-ch:
			if !ok {
				return errors.New("session bus connection closed")
			}
			if n, ok := noteFromMessage(m); ok {
				if alert, ok := noteAlert(n); ok {
					a.emit(alert)
				}
			}
		}
	}
}

// noteFromMessage decodes a Notify call:
// (app_name, replaces_id, app_icon, summary, body, actions, hints, timeout).
func noteFromMessage(m *dbus.Message) (desktopNote, bool) {
	if m.Type != dbus.TypeMethodCall || len(m.Body) < 8 {
		return desktopNote{}, false
	}
	header := func(f dbus.HeaderField) string {
		v, ok := m.Headers[f]
		if !ok {
			return ""
		}
		s, _ := v.Value().(string)
		return s
	}
	if header(dbus.FieldInterface) != notifyService || header(dbus.FieldMember) != "Notify" {
		return desktopNote{}, false
	}
	n := desktopNote{Urgency: 1}
	n.App, _ = m.Body[0].(string)
	n.Summary, _ = m.Body[3].(string)
	n.Body, _ = m.Body[4].(string)
	hints, _ := m.Body[6].(map[string]dbus.Variant)
	for k, v := range hints {
		switch k {
		case "category":
			n.Category, _ = v.Value().(string)
		case "desktop-entry":
			n.DesktopEntry, _ = v.Value().(string)
		case "urgency":
			if u, ok := v.Value().(byte); ok {
				n.Urgency = u
			}
		case "transient":
			switch t := v.Value().(type) {
			case bool:
				n.Transient = t
			case int32:
				n.Transient = t != 0
			}
		case "synchronous", "x-canonical-private-synchronous":
			n.Synchronous = true
		}
	}
	return n, true
}
