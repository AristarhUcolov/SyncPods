//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

const (
	mprisPrefix = "org.mpris.MediaPlayer2."
	mprisPath   = "/org/mpris/MediaPlayer2"
	mprisPlayer = "org.mpris.MediaPlayer2.Player"
	// playerctld proxies the most recently active player: good for remote
	// commands, but it must be skipped when pausing everything (it would
	// pause the same player twice).
	mprisProxy = "org.mpris.MediaPlayer2.playerctld"
)

// mpris controls media players (Spotify, browsers, VLC, ...) over MPRIS.
type mpris struct {
	log *slog.Logger
	bus *sessionBus
}

type mprisEntry struct {
	name   string
	status string // Playing, Paused or Stopped
}

func (m *mpris) players(ctx context.Context) (conn *dbus.Conn, list []mprisEntry, proxy bool, err error) {
	conn, err = m.bus.get()
	if err != nil {
		return nil, nil, false, fmt.Errorf("session bus: %w", err)
	}
	var names []string
	if err := conn.BusObject().CallWithContext(ctx, busName+".ListNames", 0).Store(&names); err != nil {
		return nil, nil, false, err
	}
	sort.Strings(names)
	for _, n := range names {
		switch {
		case n == mprisProxy:
			proxy = true
		case strings.HasPrefix(n, mprisPrefix):
			list = append(list, mprisEntry{name: n, status: playbackStatus(ctx, conn, n)})
		}
	}
	return conn, list, proxy, nil
}

func playbackStatus(ctx context.Context, conn *dbus.Conn, name string) string {
	var v dbus.Variant
	err := conn.Object(name, mprisPath).CallWithContext(ctx, ifaceProps+".Get", 0, mprisPlayer, "PlaybackStatus").Store(&v)
	if err != nil {
		return ""
	}
	s, _ := v.Value().(string)
	return s
}

func mprisCall(ctx context.Context, conn *dbus.Conn, name, method string) error {
	return conn.Object(name, mprisPath).CallWithContext(ctx, mprisPlayer+"."+method, 0).Err
}

// PauseIfPlaying pauses every playing player. The token lists them so that
// Resume restarts exactly those.
func (m *mpris) PauseIfPlaying() (bool, any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, list, _, err := m.players(ctx)
	if err != nil {
		return false, nil, err
	}
	var paused []string
	for _, p := range list {
		if p.status != "Playing" {
			continue
		}
		if err := mprisCall(ctx, conn, p.name, "Pause"); err != nil {
			m.log.Debug("MPRIS pause failed", "player", p.name, "err", err)
			continue
		}
		paused = append(paused, p.name)
	}
	return len(paused) > 0, paused, nil
}

// Resume restarts the players paused by PauseIfPlaying, unless they were
// closed or changed state in the meantime.
func (m *mpris) Resume(token any) error {
	names, _ := token.([]string)
	if len(names) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, err := m.bus.get()
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range names {
		if playbackStatus(ctx, conn, n) != "Paused" {
			continue
		}
		if err := mprisCall(ctx, conn, n, "Play"); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

var mprisMethods = map[platform.MediaCommand]string{
	platform.MediaPlayPause: "PlayPause",
	platform.MediaPlay:      "Play",
	platform.MediaPause:     "Pause",
	platform.MediaNext:      "Next",
	platform.MediaPrevious:  "Previous",
}

// Command sends a remote command to the most relevant player.
func (m *mpris) Command(cmd platform.MediaCommand) error {
	method, ok := mprisMethods[cmd]
	if !ok {
		return fmt.Errorf("unknown media command %q", cmd)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, list, proxy, err := m.players(ctx)
	if err != nil {
		return err
	}
	if proxy && mprisCall(ctx, conn, mprisProxy, method) == nil {
		return nil
	}
	target := ""
	for _, want := range []string{"Playing", "Paused", ""} {
		for _, p := range list {
			if target == "" && (want == "" || p.status == want) {
				target = p.name
			}
		}
	}
	if target == "" {
		return errors.New("no media player is running")
	}
	return mprisCall(ctx, conn, target, method)
}
