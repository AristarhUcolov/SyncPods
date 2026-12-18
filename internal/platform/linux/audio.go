//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// audioCtl changes the default output's volume and balance with pactl
// (PulseAudio and PipeWire) or, failing that, wpctl (WirePlumber).
type audioCtl struct {
	log   *slog.Logger
	pactl string
	wpctl string
}

func newAudioCtl(log *slog.Logger) *audioCtl {
	a := &audioCtl{log: log}
	a.pactl, _ = exec.LookPath("pactl")
	a.wpctl, _ = exec.LookPath("wpctl")
	return a
}

func (a *audioCtl) available() bool { return a.pactl != "" || a.wpctl != "" }

// runTool runs a sound tool with untranslated output.
func runTool(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if msg := strings.TrimSpace(string(ee.Stderr)); msg != "" {
				return "", fmt.Errorf("%s: %s", filepath.Base(name), msg)
			}
		}
		return "", fmt.Errorf("%s: %w", filepath.Base(name), err)
	}
	return string(out), nil
}

func (a *audioCtl) channels() ([]pactlChannel, error) {
	out, err := runTool(a.pactl, "get-sink-volume", "@DEFAULT_SINK@")
	if err != nil {
		return nil, err
	}
	chs := parsePactlVolume(out)
	if len(chs) == 0 {
		line, _, _ := strings.Cut(out, "\n")
		return nil, fmt.Errorf("pactl: unexpected output %q", line)
	}
	return chs, nil
}

func clamp01(v float64) float64 { return min(1, max(0, v)) }

func stereoArgs(l, r float64, swapped bool) []string {
	if swapped {
		return []string{pactlRaw(r), pactlRaw(l)}
	}
	return []string{pactlRaw(l), pactlRaw(r)}
}

func (a *audioCtl) Volume() (float64, error) {
	err := error(platform.ErrNotSupported)
	if a.pactl != "" {
		var chs []pactlChannel
		if chs, err = a.channels(); err == nil {
			return clamp01(maxLevel(chs)), nil
		}
	}
	if a.wpctl != "" {
		var out string
		if out, err = runTool(a.wpctl, "get-volume", "@DEFAULT_AUDIO_SINK@"); err == nil {
			if v, ok := parseWpctlVolume(out); ok {
				return clamp01(v), nil
			}
			err = fmt.Errorf("wpctl: unexpected output %q", strings.TrimSpace(out))
		}
	}
	return 0, err
}

// SetVolume changes the volume and keeps the balance.
func (a *audioCtl) SetVolume(v float64) error {
	v = clamp01(v)
	err := error(platform.ErrNotSupported)
	if a.pactl != "" {
		var chs []pactlChannel
		if chs, err = a.channels(); err == nil {
			args := []string{"set-sink-volume", "@DEFAULT_SINK@"}
			if l, r, swapped, ok := stereoLevels(chs); ok {
				nl, nr := levelsFromBalance(v, balanceFromLevels(l, r))
				args = append(args, stereoArgs(nl, nr, swapped)...)
			} else {
				args = append(args, pactlRaw(v))
			}
			if _, err = runTool(a.pactl, args...); err == nil {
				return nil
			}
		}
	}
	if a.wpctl != "" {
		_, err = runTool(a.wpctl, "set-volume", "@DEFAULT_AUDIO_SINK@", strconv.FormatFloat(v, 'f', 3, 64))
	}
	return err
}

func (a *audioCtl) Balance() (float64, error) {
	if a.pactl == "" {
		return 0, platform.ErrNotSupported
	}
	chs, err := a.channels()
	if err != nil {
		return 0, err
	}
	l, r, _, ok := stereoLevels(chs)
	if !ok {
		return 0, nil
	}
	return balanceFromLevels(l, r), nil
}

// SetBalance keeps the louder channel at the current volume.
func (a *audioCtl) SetBalance(b float64) error {
	if a.pactl == "" {
		return platform.ErrNotSupported
	}
	chs, err := a.channels()
	if err != nil {
		return err
	}
	l, r, swapped, ok := stereoLevels(chs)
	if !ok {
		return errors.New("balance needs a stereo output")
	}
	nl, nr := levelsFromBalance(max(l, r), b)
	_, err = runTool(a.pactl, append([]string{"set-sink-volume", "@DEFAULT_SINK@"}, stereoArgs(nl, nr, swapped)...)...)
	return err
}
