//go:build windows

package win

import (
	"encoding/xml"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"

	"github.com/AristarhUcolov/SyncPods/internal/assets"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// AppID is the AppUserModelID used for notifications and the taskbar.
const AppID = "SyncPods.App"

// The toast is shown by Windows PowerShell through the WinRT notification
// API. The script is constant; all data is passed in environment
// variables, so nothing user-controlled is ever parsed as code.
const toastScript = `$ErrorActionPreference = 'Stop'
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$x = New-Object Windows.Data.Xml.Dom.XmlDocument
$x.LoadXml($env:SP_TOAST_XML)
$t = New-Object Windows.UI.Notifications.ToastNotification $x
$t.Tag = $env:SP_TOAST_TAG
$t.Group = 'SyncPods'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($env:SP_TOAST_APP).Show($t)`

type notifier struct {
	log   *slog.Logger
	queue chan platform.Notification
}

func newNotifier(log *slog.Logger) *notifier {
	n := &notifier{log: log, queue: make(chan platform.Notification, 8)}
	go n.loop()
	return n
}

func (n *notifier) show(note platform.Notification) {
	select {
	case n.queue <- note:
	default:
		n.log.Warn("notification queue full")
	}
}

func (n *notifier) loop() {
	registered := false
	for note := range n.queue {
		if !registered {
			if err := RegisterAppID(); err != nil {
				n.log.Warn("cannot register notification app id", "err", err)
			}
			registered = true
		}
		if err := runToast(note); err != nil {
			n.log.Warn("toast failed", "err", err)
		}
	}
}

func escapeXML(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func runToast(note platform.Notification) error {
	doc := `<toast><visual><binding template="ToastGeneric"><text>` + escapeXML(note.Title) +
		`</text><text>` + escapeXML(note.Body) + `</text></binding></visual></toast>`
	tag := note.Tag
	if len(tag) > 16 {
		tag = tag[:16]
	}
	if tag == "" {
		tag = "syncpods"
	}
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", toastScript)
	cmd.Env = append(os.Environ(), "SP_TOAST_XML="+doc, "SP_TOAST_TAG="+tag, "SP_TOAST_APP="+AppID)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.CombinedOutput()
	if err != nil {
		return &toastError{err: err, out: strings.TrimSpace(string(out))}
	}
	return nil
}

type toastError struct {
	err error
	out string
}

func (e *toastError) Error() string { return e.err.Error() + ": " + e.out }

// DataDir is %LOCALAPPDATA%\SyncPods (cache, WebView2 data, icon).
func DataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "SyncPods")
}

// RegisterAppID registers SyncPods as a notification sender with a name and
// icon (HKCU, no administrator rights needed).
func RegisterAppID() error {
	dir := DataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	icon := filepath.Join(dir, "icon.png")
	if err := os.WriteFile(icon, assets.IconPNG, 0o644); err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\`+AppID, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue("DisplayName", "SyncPods"); err != nil {
		return err
	}
	if err := k.SetStringValue("IconUri", icon); err != nil {
		return err
	}
	return k.SetStringValue("IconBackgroundColor", "FF3B5BFD")
}
