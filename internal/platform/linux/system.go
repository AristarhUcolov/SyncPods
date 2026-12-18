//go:build linux

package linux

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// configHome is $XDG_CONFIG_HOME (~/.config).
func configHome() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config")
}

func autostartFile() string { return filepath.Join(configHome(), "autostart", "syncpods.desktop") }

// Autostart reports whether the XDG autostart entry exists and is enabled.
func (b *Backend) Autostart() (bool, error) {
	data, err := os.ReadFile(autostartFile())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		switch strings.TrimSpace(line) {
		case "Hidden=true", "X-GNOME-Autostart-enabled=false":
			return false, nil
		}
	}
	return true, nil
}

// SetAutostart writes or removes ~/.config/autostart/syncpods.desktop.
func (b *Backend) SetAutostart(on bool) error {
	path := autostartFile()
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	cmdline, err := launchCommand()
	if err != nil {
		return err
	}
	entry := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=SyncPods\n" +
		"Comment=AirPods companion\n" +
		"Exec=" + cmdline + " --minimized\n" +
		"Icon=syncpods\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n" +
		"X-GNOME-Autostart-Delay=3\n" +
		"X-KDE-autostart-after=panel\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(entry), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// launchCommand returns the Exec value that starts this program: the
// AppImage or Flatpak wrapper when there is one, else the executable.
func launchCommand() (string, error) {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return "flatpak run " + desktopExecArg(id), nil
	}
	if p := os.Getenv("APPIMAGE"); filepath.IsAbs(p) {
		return desktopExecArg(p), nil
	}
	p, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot find the program path: %w", err)
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return desktopExecArg(p), nil
}

// settingsCommands lists, per settings page, the commands that open it on
// common desktops, most common first.
var settingsCommands = map[string][][]string{
	"settings:bluetooth": {
		{"gnome-control-center", "bluetooth"},
		{"systemsettings", "kcm_bluetooth"},
		{"systemsettings5", "kcm_bluetooth"},
		{"cinnamon-settings", "bluetooth"},
		{"blueman-manager"},
		{"blueberry"},
	},
	"settings:sound": {
		{"gnome-control-center", "sound"},
		{"systemsettings", "kcm_pulseaudio"},
		{"systemsettings5", "kcm_pulseaudio"},
		{"cinnamon-settings", "sound"},
		{"pavucontrol"},
	},
	"settings:accessibility": {
		{"gnome-control-center", "universal-access"},
		{"systemsettings", "kcm_access"},
		{"systemsettings5", "kcm_access"},
		{"cinnamon-settings", "universal-access"},
	},
	"settings:notifications": {
		{"gnome-control-center", "notifications"},
		{"systemsettings", "kcm_notifications"},
		{"systemsettings5", "kcm_notifications"},
		{"cinnamon-settings", "notifications"},
	},
}

// OpenURL opens a system settings page ("settings:bluetooth", ...) or an
// https link in the default browser.
func (b *Backend) OpenURL(u string) error {
	if strings.HasPrefix(u, "settings:") {
		cands, ok := settingsCommands[u]
		if !ok {
			return fmt.Errorf("unknown settings page %q", u)
		}
		for _, c := range preferDesktop(cands, os.Getenv("XDG_CURRENT_DESKTOP")) {
			if p, err := exec.LookPath(c[0]); err == nil {
				return startDetached(p, c[1:]...)
			}
		}
		return errors.New("no settings application found")
	}
	if !strings.HasPrefix(u, "https://") {
		return errors.New("only https links can be opened")
	}
	for _, c := range [][]string{{"xdg-open", u}, {"gio", "open", u}} {
		if p, err := exec.LookPath(c[0]); err == nil {
			return startDetached(p, c[1:]...)
		}
	}
	return errors.New("xdg-open is not installed")
}

// preferDesktop moves the current desktop's settings tool to the front.
func preferDesktop(cands [][]string, desktop string) [][]string {
	d := strings.ToUpper(desktop)
	var first string
	switch {
	case strings.Contains(d, "KDE"):
		first = "systemsettings"
	case strings.Contains(d, "CINNAMON"):
		first = "cinnamon-settings"
	case strings.Contains(d, "GNOME"), strings.Contains(d, "UNITY"), strings.Contains(d, "BUDGIE"):
		first = "gnome-control-center"
	default:
		return cands
	}
	out := make([][]string, 0, len(cands))
	for _, c := range cands {
		if strings.HasPrefix(c[0], first) {
			out = append(out, c)
		}
	}
	for _, c := range cands {
		if !strings.HasPrefix(c[0], first) {
			out = append(out, c)
		}
	}
	return out
}

// startDetached starts a program in its own session, so that it outlives
// SyncPods, and reaps it when it exits.
func startDetached(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
