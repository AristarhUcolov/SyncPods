//go:build windows

package win

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return `"` + exe + `" --minimized`, nil
}

// Autostart reports whether SyncPods starts at login (this executable).
func (b *Backend) Autostart() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false, nil
	}
	defer k.Close()
	v, _, err := k.GetStringValue("SyncPods")
	if err != nil {
		return false, nil
	}
	want, err := autostartCommand()
	if err != nil {
		return false, err
	}
	return strings.EqualFold(v, want), nil
}

// SetAutostart adds or removes the HKCU Run entry.
func (b *Backend) SetAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("SyncPods"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	cmd, err := autostartCommand()
	if err != nil {
		return err
	}
	return k.SetStringValue("SyncPods", cmd)
}

var settingsPages = map[string]string{
	"settings:bluetooth":     "ms-settings:bluetooth",
	"settings:sound":         "ms-settings:sound",
	"settings:accessibility": "ms-settings:easeofaccess-audio",
	"settings:notifications": "ms-settings:notifications",
}

// OpenURL opens a web page or a system settings page. The engine only
// passes allow-listed URLs.
func (b *Backend) OpenURL(url string) error {
	if strings.HasPrefix(url, "settings:") {
		page, ok := settingsPages[url]
		if !ok {
			return errors.New("unknown settings page")
		}
		url = page
	} else if !strings.HasPrefix(url, "https://") {
		return errors.New("only https links can be opened")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// SystemLanguage returns the first preferred UI language, e.g. "ru-RU".
func (b *Backend) SystemLanguage() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return "en-US"
	}
	return langs[0]
}
