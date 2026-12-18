// Package tray shows the SyncPods icon in the system tray (Windows
// notification area, StatusNotifierItem on Linux) with battery levels and
// quick controls.
package tray

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"fyne.io/systray"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
)

// Actions are implemented by the window layer.
type Actions interface {
	ShowPage(page string)
	Quit()
}

var modes = []string{"off", "transparency", "adaptive", "anc"}

type tray struct {
	eng *core.Engine
	act Actions

	mu       sync.Mutex
	header   *systray.MenuItem
	battery  *systray.MenuItem
	noise    *systray.MenuItem
	modeItem map[string]*systray.MenuItem
	ca       *systray.MenuItem
	open     *systray.MenuItem
	support  *systray.MenuItem
	quit     *systray.MenuItem
	lastTip  string
}

// Run shows the tray icon and blocks until Quit (Linux and other systems
// where the tray owns its own event loop).
func Run(eng *core.Engine, act Actions, icon []byte) {
	systray.Run(func() { setup(eng, act, icon) }, nil)
}

// Register creates the tray icon on the calling thread, whose message loop
// must be run by the caller (Windows: the UI thread that also owns the
// WebView2 windows).
func Register(eng *core.Engine, act Actions, icon []byte) {
	systray.Register(func() { setup(eng, act, icon) }, nil)
}

// Quit removes the tray icon (and ends Run).
func Quit() { systray.Quit() }

func setup(eng *core.Engine, act Actions, icon []byte) {
	t := &tray{eng: eng, act: act, modeItem: map[string]*systray.MenuItem{}}
	systray.SetIcon(icon)
	systray.SetTooltip("SyncPods")
	systray.SetOnTapped(func() { act.ShowPage("") })

	t.header = systray.AddMenuItem("SyncPods", "")
	t.header.Disable()
	t.battery = systray.AddMenuItem("", "")
	t.battery.Disable()
	systray.AddSeparator()
	t.noise = systray.AddMenuItem("", "")
	for _, m := range modes {
		t.modeItem[m] = t.noise.AddSubMenuItemCheckbox(m, "", false)
	}
	t.ca = systray.AddMenuItemCheckbox("", "", false)
	systray.AddSeparator()
	t.open = systray.AddMenuItem("", "")
	t.support = systray.AddMenuItem("", "")
	systray.AddSeparator()
	t.quit = systray.AddMenuItem("", "")

	t.update()

	clicks(t.open, func() { act.ShowPage("") })
	clicks(t.support, func() { act.ShowPage("support") })
	clicks(t.quit, act.Quit)
	clicks(t.header, func() { act.ShowPage("") })
	clicks(t.ca, func() {
		st := eng.State()
		on := true
		if st.Device != nil && st.Device.Controls.ConversationAwareness != nil {
			on = !*st.Device.Controls.ConversationAwareness
		}
		t.command("setControl", map[string]any{"control": "conversationAwareness", "value": on})
	})
	for _, m := range modes {
		m := m
		clicks(t.modeItem[m], func() { t.command("setListeningMode", map[string]any{"mode": m}) })
	}

	sub := eng.SubscribePassive()
	go func() {
		for range sub.Messages {
		}
	}()
	go func() {
		for range sub.State {
			t.update()
		}
	}()
}

func clicks(item *systray.MenuItem, f func()) {
	go func() {
		for range item.ClickedCh {
			f()
		}
	}()
}

func (t *tray) command(name string, args any) {
	b, _ := json.Marshal(args)
	go func() {
		if err := t.eng.Command(context.Background(), name, b); err != nil {
			t.act.ShowPage("")
		}
	}()
}

// update refreshes all texts and states from the engine.
func (t *tray) update() {
	st := t.eng.State()
	lang := st.Language
	tr := func(key string) string { return i18n.T(lang, key) }

	t.mu.Lock()
	defer t.mu.Unlock()

	d := st.Device
	tip := "SyncPods"
	if d == nil {
		t.header.SetTitle(tr("tray.noDevice"))
		t.battery.Hide()
	} else {
		title := d.Name
		if !d.Connected && !d.Nearby {
			title += " — " + tr("tray.notConnected")
		}
		t.header.SetTitle(title)
		summary := t.eng.BatterySummary()
		if summary != "" && (d.Connected || d.Nearby) {
			t.battery.SetTitle(summary)
			t.battery.Show()
			tip = "SyncPods\n" + d.Name + "\n" + summary
		} else {
			t.battery.Hide()
			tip = "SyncPods\n" + d.Name
		}
	}
	if tip != t.lastTip {
		t.lastTip = tip
		systray.SetTooltip(strings.TrimSpace(tip))
	}

	ready := d != nil && d.Connected && d.AAP == core.AAPConnected
	hasNoise := st.Caps.AAP && d != nil && (d.Model.Caps.ANC || d.Model.Caps.Transparency)
	t.noise.SetTitle(tr("tray.noise"))
	if hasNoise {
		t.noise.Show()
		supported := map[string]bool{
			"off":          true,
			"transparency": d.Model.Caps.Transparency,
			"adaptive":     d.Model.Caps.Adaptive,
			"anc":          d.Model.Caps.ANC,
		}
		for _, m := range modes {
			it := t.modeItem[m]
			it.SetTitle(tr("mode." + m))
			if !supported[m] {
				it.Hide()
				continue
			}
			it.Show()
			if ready {
				it.Enable()
			} else {
				it.Disable()
			}
			if d.Controls.ListeningMode == m {
				it.Check()
			} else {
				it.Uncheck()
			}
		}
	} else {
		t.noise.Hide()
	}

	t.ca.SetTitle(tr("tray.ca"))
	if st.Caps.AAP && d != nil && d.Model.Caps.ConversationAwareness {
		t.ca.Show()
		if ready {
			t.ca.Enable()
		} else {
			t.ca.Disable()
		}
		if d.Controls.ConversationAwareness != nil && *d.Controls.ConversationAwareness {
			t.ca.Check()
		} else {
			t.ca.Uncheck()
		}
	} else {
		t.ca.Hide()
	}

	t.open.SetTitle(tr("tray.open"))
	t.support.SetTitle("♥ " + tr("tray.support"))
	t.quit.SetTitle(tr("tray.quit"))
}
