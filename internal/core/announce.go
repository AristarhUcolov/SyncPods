package core

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Announcements (like Siri's Announce Calls and Announce Notifications) and
// head gestures for calls (nod to answer, shake your head to decline).

const (
	// announceMaxRunes clips long messages.
	announceMaxRunes = 240
	// announceRepeat: the same text for the same alert is not repeated
	// within this time (apps update their notifications).
	announceRepeat = 10 * time.Minute
	// gestureCallTimeout ends a gesture session if the call keeps ringing.
	gestureCallTimeout = 30 * time.Second
	// gestureTestTimeout ends "try it out" sessions.
	gestureTestTimeout = 60 * time.Second
)

type spokenEntry struct {
	text string
	at   time.Time
}

// gestureSession listens for head gestures while a call rings or while the
// user tries gestures out.
type gestureSession struct {
	det    *GestureDetector
	key    string // alert key of the ringing call
	caller string
	test   bool
	// started: SyncPods turned head tracking on for this session.
	started bool
	until   time.Time
}

// wornLocked reports whether the AirPods are connected and, when ear
// detection knows, at least one of them is in an ear.
func (e *Engine) wornLocked() bool {
	d := e.dev
	return d != nil && d.Connected && (!d.Ear.Known || d.Ear.Count > 0)
}

func (e *Engine) onAlert(a platform.Alert) {
	st := e.store.Get()
	lang := i18n.Resolve(st.Language, e.sysLang)
	e.mu.Lock()
	if !e.wornLocked() {
		e.mu.Unlock()
		return
	}
	switch a.Kind {
	case platform.AlertCall:
		gestures := e.callGesturesLocked(a, st)
		if st.AnnounceCalls && e.caps.AnnounceCalls {
			name := strings.TrimSpace(a.Title)
			if name == "" {
				name = i18n.T(lang, "announce.unknownCaller")
			}
			key := "announce.call"
			if gestures {
				key = "announce.callGestures"
			}
			e.speakLocked(a.Key, i18n.T(lang, key, "name", clip(name, 60)), lang)
		}
	case platform.AlertMessage:
		ringing := e.gest != nil && !e.gest.test
		if st.AnnounceMessages && e.caps.Announce && !ringing {
			e.speakLocked(a.Key, messageText(lang, a), lang)
		}
	}
	e.mu.Unlock()
	e.changed()
}

func (e *Engine) onAlertEnded(key string) {
	e.mu.Lock()
	delete(e.spoken, key)
	if g := e.gest; g != nil && !g.test && g.key == key {
		e.endGesturesLocked()
	}
	e.mu.Unlock()
	e.changed()
}

// messageText builds "Anna says: See you at six".
func messageText(lang string, a platform.Alert) string {
	from := clip(strings.TrimSpace(a.Title), 60)
	body := clip(strings.Join(strings.Fields(a.Body), " "), announceMaxRunes)
	app := strings.TrimSpace(a.App)
	switch {
	case from != "" && body != "":
		return i18n.T(lang, "announce.message", "name", from, "text", body)
	case from != "":
		return i18n.T(lang, "announce.messageFrom", "name", from)
	case body != "" && app != "":
		return i18n.T(lang, "announce.messageApp", "app", app, "text", body)
	}
	return body
}

// clip shortens s to n runes.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// speakLocked reads text aloud once per alert.
func (e *Engine) speakLocked(key, text, lang string) {
	if text == "" {
		return
	}
	if p, ok := e.spoken[key]; ok && p.text == text && time.Since(p.at) < announceRepeat {
		return
	}
	if key != "" {
		e.spoken[key] = spokenEntry{text: text, at: time.Now()}
	}
	e.publishLocked("announce", map[string]string{"text": text})
	sp, ok := e.backend.(platform.Speaker)
	if !ok {
		return
	}
	e.enqueue(func() {
		if err := sp.Speak(text, lang); err != nil {
			e.log.Warn("announcement failed", "err", err)
		}
	})
}

// applyWatchLocked tells the backend whether to watch for calls and
// messages: only while a feature that needs them is on.
func (e *Engine) applyWatchLocked() {
	w, ok := e.backend.(platform.AlertWatcher)
	if !ok {
		return
	}
	st := e.store.Get()
	want := (st.AnnounceMessages && e.caps.Announce) || (st.AnnounceCalls && e.caps.AnnounceCalls) ||
		(st.HeadGestures && st.Experimental && e.caps.CallControl)
	if e.watching != nil && *e.watching == want {
		return
	}
	e.watching = ptr(want)
	e.enqueue(func() { w.WatchAlerts(want) })
}

// gesturesReadyLocked reports why head gestures can't run, or nil.
func (e *Engine) gesturesReadyLocked() error {
	if _, err := e.clientLocked(); err != nil {
		return err
	}
	if !e.dev.Model.Caps.HeadTracking {
		return cmdErr("not-supported", "these AirPods have no motion sensors")
	}
	return nil
}

// callGesturesLocked starts listening for head gestures when a call rings.
func (e *Engine) callGesturesLocked(a platform.Alert, st Settings) bool {
	if !st.HeadGestures || !st.Experimental || !e.caps.CallControl || e.caps.CallSetup != "" {
		return false
	}
	if _, ok := e.backend.(platform.CallController); !ok || e.gesturesReadyLocked() != nil {
		return false
	}
	if g := e.gest; g != nil && !g.test {
		return g.key == a.Key // already listening for this call
	}
	e.beginGesturesLocked(a.Key, strings.TrimSpace(a.Title), false)
	return true
}

func (e *Engine) beginGesturesLocked(key, caller string, test bool) {
	started := e.gest != nil && e.gest.started
	if !e.dev.HeadTracking {
		c := e.session.client
		e.dev.HeadTracking = true
		started = true
		e.enqueue(func() { _ = c.Send(aap.StartHeadTracking()) })
	}
	timeout := gestureCallTimeout
	if test {
		timeout = gestureTestTimeout
	}
	e.gest = &gestureSession{det: NewGestureDetector(), key: key, caller: caller, test: test,
		started: started, until: time.Now().Add(timeout)}
	e.log.Info("listening for head gestures", "test", test)
}

// endGesturesLocked stops the gesture session, and head tracking if the
// session started it.
func (e *Engine) endGesturesLocked() {
	g := e.gest
	e.gest = nil
	if g == nil || !g.started || e.dev == nil || !e.dev.HeadTracking {
		return
	}
	e.dev.HeadTracking = false
	if e.session != nil && e.session.client != nil {
		c := e.session.client
		e.enqueue(func() { _ = c.Send(aap.StopHeadTracking()) })
	}
}

// onHeadSampleLocked feeds the gesture detector.
func (e *Engine) onHeadSampleLocked(s aap.HeadTracking, at time.Time) {
	g := e.gest
	if g == nil {
		return
	}
	gesture := g.det.Add(float64(s.HorizontalAccel), float64(s.VerticalAccel), at)
	if gesture == GestureNone {
		return
	}
	e.log.Info("head gesture", "gesture", gesture, "test", g.test)
	e.publishLocked("gesture", map[string]any{"gesture": gesture.String(), "test": g.test, "call": g.caller})
	if g.test {
		return // the detector has reset itself; keep listening
	}
	cc, ok := e.backend.(platform.CallController)
	e.endGesturesLocked()
	if !ok {
		return
	}
	e.enqueue(func() {
		var err error
		if gesture == GestureNod {
			err = cc.AnswerCall()
		} else {
			err = cc.DeclineCall()
		}
		if err != nil {
			e.log.Warn("call control failed", "gesture", gesture, "err", err)
		}
	})
}

// housekeepAnnounceLocked ends stale gesture sessions and forgets old
// announcements. It reports whether the state changed.
func (e *Engine) housekeepAnnounceLocked(now time.Time) bool {
	changed := false
	if g := e.gest; g != nil && (now.After(g.until) || (g.test && e.windowsLocked() == 0)) {
		e.endGesturesLocked()
		changed = true
	}
	for k, s := range e.spoken {
		if now.Sub(s.at) > announceRepeat {
			delete(e.spoken, k)
		}
	}
	return changed
}

func (e *Engine) gestureStateLocked() *GestureState {
	if e.gest == nil {
		return nil
	}
	return &GestureState{Call: e.gest.caller, Test: e.gest.test}
}

// pollShare refreshes the audio outputs for "share audio" (action goroutine).
func (e *Engine) pollShare() {
	sh, ok := e.backend.(platform.AudioSharer)
	if !ok {
		return
	}
	outs, err := sh.AudioOutputs()
	if err != nil {
		e.log.Debug("listing audio outputs failed", "err", err)
	}
	if outs == nil {
		outs = []platform.AudioOutput{}
	}
	active := sh.Sharing()
	e.mu.Lock()
	ns := &ShareState{Outputs: outs, Active: active}
	if e.dev != nil && e.dev.Address != "" {
		for _, o := range outs {
			if o.Bluetooth && platform.NormalizeAddress(o.Address) == e.dev.Address {
				ns.AirPods = o.ID
			}
		}
	}
	changed := !sameShare(e.share, ns)
	e.share = ns
	e.mu.Unlock()
	if changed {
		e.changed()
	}
}

func sameShare(a, b *ShareState) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.AirPods != b.AirPods || len(a.Outputs) != len(b.Outputs) || strings.Join(a.Active, "\x00") != strings.Join(b.Active, "\x00") {
		return false
	}
	for i := range a.Outputs {
		if a.Outputs[i] != b.Outputs[i] {
			return false
		}
	}
	return true
}
