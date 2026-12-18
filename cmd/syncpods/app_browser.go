//go:build !windows

package main

import (
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/AristarhUcolov/SyncPods/internal/assets"
	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/server"
	"github.com/AristarhUcolov/SyncPods/internal/tray"
)

// browserApp shows the interface in a browser window (app mode of a
// Chromium-based browser when available) and lives in the tray.
type browserApp struct {
	eng  *core.Engine
	srv  *server.Server
	log  *slog.Logger
	opt  options
	once sync.Once
}

func newApp(eng *core.Engine, srv *server.Server, log *slog.Logger, opt options) application {
	return &browserApp{eng: eng, srv: srv, log: log, opt: opt}
}

// Run shows the tray icon; it blocks until Quit.
func (a *browserApp) Run() {
	runtime.LockOSThread()
	tray.Run(a.eng, a, assets.TrayPNG)
}

func (a *browserApp) ShowMain() { a.ShowPage("") }

func (a *browserApp) ShowPage(page string) {
	url := a.srv.LaunchURL("/")
	if page != "" {
		url += "#/" + page
	}
	if err := openWindow(url, a.opt.browser); err != nil {
		a.log.Error("cannot open the interface", "err", err)
	}
}

func (a *browserApp) SupportsPopup() bool                { return false }
func (a *browserApp) ShowPopup(info core.PopupInfo) bool { return false }

func (a *browserApp) Quit() { a.once.Do(tray.Quit) }

// appBrowsers open a URL as a standalone app window.
var appBrowsers = []string{
	"chromium", "chromium-browser", "google-chrome-stable", "google-chrome",
	"brave-browser", "microsoft-edge-stable", "microsoft-edge", "vivaldi-stable",
}

// openWindow opens url in an app-mode browser window, or in the default
// browser. SYNCPODS_BROWSER overrides the browser command.
func openWindow(url string, plain bool) error {
	if b := strings.TrimSpace(os.Getenv("SYNCPODS_BROWSER")); b != "" {
		return start(b, url)
	}
	if !plain {
		for _, b := range appBrowsers {
			if p, err := exec.LookPath(b); err == nil {
				return start(p, "--app="+url, "--class=SyncPods", "--window-size=1080,760")
			}
		}
	}
	switch runtime.GOOS {
	case "darwin":
		return start("open", url)
	default:
		return start("xdg-open", url)
	}
}

func start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
