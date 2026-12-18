//go:build linux

package linux

import (
	"bytes"
	"context"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/AristarhUcolov/SyncPods/internal/assets"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

const (
	notifyService = "org.freedesktop.Notifications"
	notifyPath    = "/org/freedesktop/Notifications"
)

var markupEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// notifier shows desktop notifications (GNOME, KDE, XFCE, dunst, mako...)
// from its own goroutine so that a slow notification daemon never blocks
// the engine. A notification with a tag replaces the previous one.
type notifier struct {
	log *slog.Logger
	bus *sessionBus
	ch  chan platform.Notification

	// Used by the worker goroutine only.
	ids    map[string]uint32
	icon   string
	markup *bool
}

func newNotifier(log *slog.Logger, bus *sessionBus) *notifier {
	n := &notifier{log: log, bus: bus, ch: make(chan platform.Notification, 16), ids: map[string]uint32{}}
	go func() {
		for x := range n.ch {
			n.send(x)
		}
	}()
	return n
}

func (n *notifier) show(x platform.Notification) {
	select {
	case n.ch <- x:
	default:
		n.log.Warn("notification dropped", "title", x.Title)
	}
}

func (n *notifier) send(x platform.Notification) {
	conn, err := n.bus.get()
	if err != nil {
		n.log.Warn("notifications unavailable", "err", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	obj := conn.Object(notifyService, notifyPath)
	if n.markup == nil {
		var caps []string
		if obj.CallWithContext(ctx, notifyService+".GetCapabilities", 0).Store(&caps) == nil {
			m := slices.Contains(caps, "body-markup")
			n.markup = &m
		}
	}
	body := x.Body
	if n.markup != nil && *n.markup {
		body = markupEscaper.Replace(body)
	}
	hints := map[string]dbus.Variant{
		"desktop-entry": dbus.MakeVariant("syncpods"),
		"category":      dbus.MakeVariant("device"),
	}
	var id uint32
	err = obj.CallWithContext(ctx, notifyService+".Notify", 0,
		"SyncPods", n.ids[x.Tag], n.iconURI(), x.Title, body, []string{}, hints, int32(-1)).Store(&id)
	if err != nil {
		n.log.Warn("notification failed", "err", err)
		return
	}
	if x.Tag != "" {
		n.ids[x.Tag] = id
	}
}

// iconURI writes the app icon to the data directory once and returns its
// file:// URI.
func (n *notifier) iconURI() string {
	if n.icon != "" {
		return n.icon
	}
	dir := dataDir()
	p := filepath.Join(dir, "icon.png")
	if old, err := os.ReadFile(p); err != nil || !bytes.Equal(old, assets.IconPNG) {
		if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(p, assets.IconPNG, 0o644) != nil {
			return ""
		}
	}
	n.icon = (&url.URL{Scheme: "file", Path: p}).String()
	return n.icon
}

// dataDir is $XDG_DATA_HOME/SyncPods (~/.local/share/SyncPods).
func dataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "SyncPods")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "SyncPods")
}
