package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Error is a command error with a stable code the UI can translate.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func cmdErr(code, format string, args ...any) error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// ErrorCode returns the code of a command error ("failed" for other errors).
func ErrorCode(err error) string {
	var ce *Error
	if errors.As(err, &ce) {
		return ce.Code
	}
	if errors.Is(err, platform.ErrNotSupported) {
		return "not-supported"
	}
	return "failed"
}

// Project links.
const (
	RepoURL         = "https://github.com/AristarhUcolov/SyncPods"
	KofiURL         = "https://ko-fi.com/AristarhUcolov"
	BuyMeCoffeeURL  = "https://buymeacoffee.com/aristarh.ucolov"
	DonationAlerts  = "https://www.donationalerts.com/c/aristarh_ucolov"
	settingsPrefix  = "settings:"
	repoURLWithPath = RepoURL + "/"
)

var allowedURLs = map[string]bool{
	RepoURL:                  true,
	KofiURL:                  true,
	BuyMeCoffeeURL:           true,
	DonationAlerts:           true,
	"settings:bluetooth":     true,
	"settings:sound":         true,
	"settings:accessibility": true,
	"settings:notifications": true,
	// Where Microsoft keeps BitLocker recovery keys (the driver setup).
	"https://account.microsoft.com/devices/recoverykey": true,
	// Android: the notification access page (announcements) and the app's
	// own settings page (permissions).
	"settings:notification-access":             true,
	"settings:app":                             true,
	"https://github.com/kavishdevar/librepods": true,
}

// URLAllowed reports whether the UI may open url in the system browser.
func URLAllowed(url string) bool {
	return allowedURLs[url] || strings.HasPrefix(url, repoURLWithPath)
}

func decode(args json.RawMessage, v any) error {
	if len(args) == 0 {
		args = []byte("{}")
	}
	if err := json.Unmarshal(args, v); err != nil {
		return cmdErr("invalid", "invalid arguments: %v", err)
	}
	return nil
}

var boolControls = map[string]aap.ControlID{
	"conversationAwareness": aap.CtlConversationAwareness,
	"personalizedVolume":    aap.CtlPersonalizedVolume,
	"oneBudAnc":             aap.CtlOneBudANC,
	"volumeSwipe":           aap.CtlVolumeSwipe,
	"earDetection":          aap.CtlEarDetection,
	"allowOff":              aap.CtlAllowOffOption,
	"caseSounds":            aap.CtlInCaseTone,
	"sleepDetection":        aap.CtlSleepDetection,
	"chargeLimit":           aap.CtlDynamicEndOfCharge,
	"amplificationSwipe":    aap.CtlAmplificationSwipe,
}

var levelControls = map[string]struct {
	id  aap.ControlID
	max int
}{
	"adaptiveStrength": {aap.CtlAdaptiveStrength, 100},
	"pressSpeed":       {aap.CtlPressSpeed, 2},
	"holdDuration":     {aap.CtlPressHoldDuration, 2},
	"micMode":          {aap.CtlMicMode, 2},
	"toneVolume":       {aap.CtlChimeVolume, 100},
	"swipeDuration":    {aap.CtlVolumeSwipeInterval, 2},
}

// Command executes a UI command.
func (e *Engine) Command(ctx context.Context, name string, args json.RawMessage) error {
	switch name {
	case "setListeningMode":
		var a struct {
			Mode string `json:"mode"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		m, ok := aap.ParseListeningMode(a.Mode)
		if !ok {
			return cmdErr("invalid", "unknown listening mode %q", a.Mode)
		}
		return e.sendControl(aap.SetListeningMode(m), func(c *Controls) { c.ListeningMode = a.Mode })

	case "setListeningCycle":
		var a struct {
			Modes []string `json:"modes"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		var modes []aap.ListeningMode
		var names []string
		for _, s := range a.Modes {
			if m, ok := aap.ParseListeningMode(s); ok {
				modes = append(modes, m)
				names = append(names, s)
			}
		}
		if len(modes) < 2 {
			return cmdErr("cycle-min", "select at least two modes")
		}
		return e.sendControl(aap.SetListeningModeCycle(modes), func(c *Controls) { c.ListeningCycle = names })

	case "setControl":
		var a struct {
			Control string          `json:"control"`
			Value   json.RawMessage `json:"value"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		if a.Control == "hangUpOnce" {
			var on bool
			if err := json.Unmarshal(a.Value, &on); err != nil {
				return cmdErr("invalid", "value must be a boolean")
			}
			return e.sendControl(aap.SetCallManagement(on), func(c *Controls) { c.HangUpOnce = ptr(on) })
		}
		if id, ok := boolControls[a.Control]; ok {
			var on bool
			if err := json.Unmarshal(a.Value, &on); err != nil {
				return cmdErr("invalid", "value must be a boolean")
			}
			return e.sendControl(aap.ControlBool(id, on), func(c *Controls) {
				applyControl(c, aap.ControlValue{ID: id, Data: [4]byte{aap.BoolByte(on)}})
			})
		}
		if lc, ok := levelControls[a.Control]; ok {
			var v int
			if err := json.Unmarshal(a.Value, &v); err != nil || v < 0 || v > lc.max {
				return cmdErr("invalid", "value must be 0..%d", lc.max)
			}
			return e.sendControl(aap.Control(lc.id, byte(v)), func(c *Controls) {
				applyControl(c, aap.ControlValue{ID: lc.id, Data: [4]byte{byte(v)}})
			})
		}
		return cmdErr("invalid", "unknown control %q", a.Control)

	case "setTransparency":
		var v TransparencyView
		if err := decode(args, &v); err != nil {
			return err
		}
		return e.setTransparency(ctx, v)

	case "setLoudSoundReduction":
		var a struct {
			On bool `json:"on"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		return e.setLoudSoundReduction(ctx, a.On)

	case "setHearingAid":
		var a struct {
			On bool `json:"on"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		return e.setHearingAid(ctx, a.On)

	case "setHearingAidSettings":
		var v HearingAidView
		if err := decode(args, &v); err != nil {
			return err
		}
		return e.setHearingAidSettings(ctx, v)

	case "importKeys":
		var a struct {
			Code string `json:"code"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		k, err := ParseKeyCode(a.Code)
		if err != nil {
			return cmdErr("keys-invalid", "%v", err)
		}
		return e.importKeys(k)

	case "setEQ":
		var eq aap.CustomEQ
		if err := decode(args, &eq); err != nil {
			return err
		}
		pkt, err := aap.SetCustomEQ(eq)
		if err != nil {
			return cmdErr("invalid", "%v", err)
		}
		return e.sendControl(pkt, func(c *Controls) { c.EQ = &eq })

	case "rename":
		var a struct {
			Name string `json:"name"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		n := strings.TrimSpace(a.Name)
		if n == "" || len(n) > aap.MaxNameLength || !utf8.ValidString(n) {
			return cmdErr("name-invalid", "name must be 1..%d bytes", aap.MaxNameLength)
		}
		pkt, err := aap.Rename(n)
		if err != nil {
			return cmdErr("name-invalid", "%v", err)
		}
		if err := e.sendRaw(pkt); err != nil {
			return err
		}
		e.mu.Lock()
		if e.dev != nil {
			e.dev.Name = n
			if e.dev.Info != nil {
				info := *e.dev.Info
				info.Name = n
				e.dev.Info = &info
			}
		}
		e.mu.Unlock()
		e.changed()
		return nil

	case "headTracking":
		var a struct {
			On bool `json:"on"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		e.mu.Lock()
		if g := e.gest; g != nil {
			// A gesture session needs the stream: the user now owns it
			// (on), or the session stops it when it ends (off).
			g.started = !a.On
			if !a.On {
				e.mu.Unlock()
				return nil
			}
		}
		c, err := e.clientLocked()
		if err != nil {
			e.mu.Unlock()
			return err
		}
		if a.On {
			e.startHeadLocked(c)
		} else {
			e.stopHeadLocked(c)
		}
		e.dev.HeadTracking = a.On
		e.mu.Unlock()
		e.changed()
		return nil

	case "reconnectAAP":
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.dev == nil || !e.dev.Connected {
			return cmdErr("no-device", "no AirPods connected")
		}
		if !e.caps.AAP {
			return platform.ErrNotSupported
		}
		e.stopAAPLocked()
		if c, ok := e.classic[e.dev.Address]; ok {
			e.startAAPIfPossibleLocked(c)
		}
		return nil

	case "connect", "disconnect":
		var a struct {
			Address string `json:"address"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		addr := platform.NormalizeAddress(a.Address)
		if addr == "" {
			return cmdErr("invalid", "address required")
		}
		if !e.capsNow().ConnectControl {
			return platform.ErrNotSupported
		}
		cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		var err error
		if name == "connect" {
			err = e.backend.Connect(cctx, addr)
		} else {
			err = e.backend.Disconnect(cctx, addr)
		}
		if err != nil {
			return cmdErr("connect-failed", "%v", err)
		}
		return nil

	case "selectDevice":
		var a struct {
			Address string `json:"address"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		addr := platform.NormalizeAddress(a.Address)
		if err := e.store.Update(func(s *Settings) { s.PreferredDevice = addr }); err != nil {
			return err
		}
		e.mu.Lock()
		if c, ok := e.classic[addr]; ok && c.Connected && (e.dev == nil || e.dev.Address != addr) {
			e.selectDeviceLocked(c, e.store.Get())
		}
		e.mu.Unlock()
		e.changed()
		return nil

	case "media":
		var a struct {
			Action string `json:"action"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		m := e.backend.Media()
		if m == nil {
			return platform.ErrNotSupported
		}
		return m.Command(platform.MediaCommand(a.Action))

	case "setVolume", "setBalance":
		var a struct {
			Value float64 `json:"value"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		vol := e.backend.Volume()
		if vol == nil {
			return platform.ErrNotSupported
		}
		var err error
		if name == "setVolume" {
			err = vol.SetVolume(a.Value)
		} else {
			err = vol.SetBalance(a.Value)
		}
		if err != nil {
			return err
		}
		e.pollAudio()
		return nil

	case "setAutostart":
		var a struct {
			On bool `json:"on"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		if err := e.backend.SetAutostart(a.On); err != nil {
			return err
		}
		on, err := e.backend.Autostart()
		if err != nil {
			on = a.On
		}
		e.mu.Lock()
		e.autostart = on
		e.mu.Unlock()
		e.changed()
		return nil

	case "testPopup":
		e.mu.Lock()
		info := PopupInfo{Name: "AirPods Pro", Model: models.LookupOrUnknown(0x2024), At: time.Now(),
			Left: BatteryPart{Level: 80, Available: true}, Right: BatteryPart{Level: 70, Available: true},
			Case: BatteryPart{Level: 50, Charging: true, Available: true}, Single: BatteryPart{Level: -1}}
		if d := e.dev; d != nil {
			info.Name, info.Model, info.Connected, info.Mine = d.Name, d.Model, d.Connected, true
			info.Left, info.Right, info.Case, info.Single = d.Battery.Left, d.Battery.Right, d.Battery.Case, d.Battery.Single
		}
		e.showPopupLocked(info)
		e.mu.Unlock()
		return nil

	case "testNotification":
		go e.notify("test", "SyncPods", e.T("notify.test"))
		return nil

	case "testAnnounce":
		if _, ok := e.backend.(platform.Speaker); !ok || !e.capsNow().Announce {
			return platform.ErrNotSupported
		}
		lang := e.Lang()
		e.mu.Lock()
		e.speakLocked("", i18n.T(lang, "announce.test"), lang)
		e.mu.Unlock()
		return nil

	case "gestureTest":
		var a struct {
			On bool `json:"on"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		e.mu.Lock()
		var err error
		switch {
		case !a.On:
			if e.gest != nil && e.gest.test {
				e.endGesturesLocked()
			}
		case e.gest != nil && !e.gest.test:
			err = cmdErr("busy", "a call is ringing")
		default:
			if err = e.gesturesReadyLocked(); err == nil {
				e.beginGesturesLocked("", "", true)
			}
		}
		e.mu.Unlock()
		e.changed()
		return err

	case "shareAudio":
		var a struct {
			With string `json:"with"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		sh, ok := e.backend.(platform.AudioSharer)
		if !ok || !e.capsNow().AudioShare {
			return platform.ErrNotSupported
		}
		outs, err := sh.AudioOutputs()
		if err != nil {
			return cmdErr("share-failed", "%v", err)
		}
		e.mu.Lock()
		addr := ""
		if e.dev != nil && e.dev.Connected {
			addr = e.dev.Address
		}
		e.mu.Unlock()
		if addr == "" {
			return cmdErr("no-device", "no AirPods connected")
		}
		var pods, other string
		for _, o := range outs {
			if o.Bluetooth && platform.NormalizeAddress(o.Address) == addr {
				pods = o.ID
			} else if o.ID == a.With {
				other = o.ID
			}
		}
		if pods == "" {
			return cmdErr("share-no-airpods", "the AirPods are not an audio output")
		}
		if other == "" {
			return cmdErr("invalid", "unknown audio output %q", a.With)
		}
		if err := sh.StartSharing([]string{pods, other}); err != nil {
			return cmdErr("share-failed", "%v", err)
		}
		e.pollShare()
		return nil

	case "stopSharing":
		sh, ok := e.backend.(platform.AudioSharer)
		if !ok {
			return platform.ErrNotSupported
		}
		if err := sh.StopSharing(); err != nil {
			return cmdErr("share-failed", "%v", err)
		}
		e.pollShare()
		return nil

	case "driver":
		var a struct {
			Step string `json:"step"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		return e.driverStep(a.Step)

	case "driverStatus":
		if _, ok := e.backend.(platform.DriverSetup); !ok {
			return platform.ErrNotSupported
		}
		e.refreshDriver()
		return nil

	case "openURL":
		var a struct {
			URL string `json:"url"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		if !URLAllowed(a.URL) {
			return cmdErr("invalid", "url not allowed")
		}
		return e.backend.OpenURL(a.URL)

	case "demo":
		var a struct {
			Action string `json:"action"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		dc, ok := e.backend.(platform.DemoController)
		if !ok {
			return platform.ErrNotSupported
		}
		return dc.DemoAction(a.Action)

	case "showMain", "quit":
		e.mu.Lock()
		ui := e.ui
		e.mu.Unlock()
		if ui == nil {
			return platform.ErrNotSupported
		}
		if name == "quit" {
			go ui.Quit()
		} else {
			go ui.ShowMain()
		}
		return nil
	}
	return cmdErr("invalid", "unknown command %q", name)
}

// capsNow returns the platform capabilities (they change when the user
// grants a permission).
func (e *Engine) capsNow() platform.Caps {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.caps
}

func (e *Engine) clientLocked() (*aap.Client, error) {
	if e.dev == nil || !e.dev.Connected {
		return nil, cmdErr("no-device", "no AirPods connected")
	}
	if !e.caps.AAP {
		return nil, platform.ErrNotSupported
	}
	if e.session == nil || e.session.client == nil {
		return nil, cmdErr("no-control", "the control channel is not connected")
	}
	return e.session.client, nil
}

func (e *Engine) sendRaw(pkt []byte) error {
	e.mu.Lock()
	c, err := e.clientLocked()
	e.mu.Unlock()
	if err != nil {
		return err
	}
	if err := c.Send(pkt); err != nil {
		return cmdErr("send-failed", "%v", err)
	}
	return nil
}

func (e *Engine) sendControl(pkt []byte, apply func(*Controls)) error {
	if err := e.sendRaw(pkt); err != nil {
		return err
	}
	e.mu.Lock()
	if e.dev != nil && apply != nil {
		c := e.dev.Controls
		apply(&c)
		e.dev.Controls = c
	}
	e.mu.Unlock()
	e.changed()
	return nil
}

// PatchSettings applies a partial settings update from the UI.
func (e *Engine) PatchSettings(patch []byte) (Settings, error) {
	before := e.store.Get()
	st, err := e.store.Patch(patch)
	if err != nil {
		return st, cmdErr("invalid", "%v", err)
	}
	e.mu.Lock()
	if st.ModelOverride != before.ModelOverride && e.dev != nil {
		// Not the current model's ID: that may be the choice just undone.
		// A broadcast corrects a guess within seconds.
		var pid uint16
		if c, ok := e.classic[e.dev.Address]; ok {
			pid = c.ProductID
		}
		e.dev.Model, e.dev.ModelSource = e.modelForLocked(pid, e.dev.Name, e.dev.Address, st)
		e.refineModelByNumberLocked(st)
	}
	if st.PreferredDevice != before.PreferredDevice {
		if c, ok := e.classic[st.PreferredDevice]; ok && c.Connected {
			e.selectDeviceLocked(c, st)
		}
	}
	if g := e.gest; g != nil && !g.test && !(st.HeadGestures && st.Experimental) {
		e.endGesturesLocked()
	}
	e.applyScanningLocked()
	e.applyWatchLocked()
	e.mu.Unlock()
	e.changed()
	return st, nil
}
