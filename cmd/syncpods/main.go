// SyncPods brings the AirPods experience of iPhone to Windows and Linux:
// battery levels, ear detection with automatic pause, the case-open pop-up,
// noise control and more. See README.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/instance"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
	"github.com/AristarhUcolov/SyncPods/internal/server"
	"github.com/AristarhUcolov/SyncPods/internal/status"
	"github.com/AristarhUcolov/SyncPods/internal/ui"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "1.3.0"

type options struct {
	minimized bool
	demo      bool
	port      int
	browser   bool
	debug     bool
	configDir string
}

// application is the window layer of a platform.
type application interface {
	core.UIHooks
	ShowPage(page string)
	// Run blocks until Quit.
	Run()
}

func main() {
	var opt options
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.BoolVar(&opt.minimized, "minimized", false, "start in the tray without opening the window")
	flag.BoolVar(&opt.demo, "demo", false, "simulate AirPods (no Bluetooth needed)")
	flag.IntVar(&opt.port, "port", 0, "port of the local UI server (0 = random)")
	flag.BoolVar(&opt.browser, "browser", false, "show the interface in the web browser")
	flag.BoolVar(&opt.debug, "debug", false, "verbose logging and developer tools")
	flag.StringVar(&opt.configDir, "config", "", "settings directory (default: per-user config directory)")
	statusMode := flag.Bool("status", false, "print the battery of the connected AirPods from the running SyncPods, for status bars and scripts")
	format := flag.String("format", "text", "with -status: text, json or waybar")
	follow := flag.Bool("follow", false, "with -status: keep running and print a new line whenever it changes")
	driverStep := flag.String("driver-setup", "", "internal: run a step of the driver setup (Windows, as administrator)")
	driverLog := flag.String("driver-log", "", "internal: with -driver-setup, the log to write to")
	flag.Parse()
	if *driverStep != "" {
		os.Exit(runDriverStep(*driverStep, *driverLog))
	}
	if *showVersion || *statusMode {
		attachConsole()
	}
	if *showVersion {
		fmt.Println("SyncPods", version)
		return
	}
	if *statusMode {
		os.Exit(runStatus(configDir(opt), *format, *follow))
	}
	os.Exit(run(opt))
}

// configDir is where the settings, the log and the battery history live.
func configDir(opt options) string {
	if opt.configDir != "" {
		return opt.configDir
	}
	dir := core.ConfigDir()
	if opt.demo {
		dir = filepath.Join(dir, "demo")
	}
	return dir
}

// runStatus prints what the running SyncPods sees, once or (follow) on
// every change, for waybar, polybar and the like. See docs/BUILD.md.
func runStatus(dir, format string, follow bool) int {
	if !status.ValidFormat(format) {
		fmt.Fprintf(os.Stderr, "unknown format %q: use %s\n", format, strings.Join(status.Formats, ", "))
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := status.Run(ctx, dir, format, follow, os.Stdout); err != nil {
		return 1
	}
	return 0
}

func run(opt options) int {
	dir := configDir(opt)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "cannot create settings directory:", err)
		return 1
	}
	log, closeLog := newLogger(dir, opt.debug)
	defer closeLog()

	// Single instance: a second launch just shows the running window.
	if info, ok := instance.Running(dir); ok {
		log.Info("already running, showing the window", "pid", info.PID)
		allowForeground(info.PID)
		if err := instance.Show(info); err != nil {
			log.Error("cannot reach the running instance", "err", err)
			return 1
		}
		return 0
	}

	var backend platform.Backend = newBackend(log)
	if opt.demo {
		// Simulated AirPods, but real links, notifications and language.
		d := demo.New(log)
		d.OpenURLFunc = backend.OpenURL
		d.NotifyFunc = backend.Notify
		d.Lang = backend.SystemLanguage()
		backend = d
	}
	store := core.NewSettingsStore(dir)
	eng := core.NewEngine(backend, store, log, version)

	srv, err := server.New(eng, ui.FS(), opt.port, log)
	if err != nil {
		log.Error("cannot start the UI server", "err", err)
		return 1
	}
	go func() {
		if err := srv.Serve(); err != nil {
			log.Error("UI server stopped", "err", err)
		}
	}()
	if err := instance.Write(dir, instance.Info{Port: srv.Port(), Token: srv.Token(), PID: os.Getpid()}); err != nil {
		log.Warn("cannot write instance file", "err", err)
	}
	defer instance.Remove(dir)
	log.Info("SyncPods started", "version", version, "platform", backend.Name(), "port", srv.Port())

	ctx, cancel := context.WithCancel(context.Background())
	engineDone := make(chan struct{})
	go func() {
		defer close(engineDone)
		if err := eng.Run(ctx); err != nil {
			log.Error("engine stopped", "err", err)
		}
	}()

	app := newApp(eng, srv, log, opt)
	eng.SetUI(app)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		app.Quit()
	}()

	if !opt.minimized && !store.Get().StartMinimized {
		app.ShowMain()
	}
	app.Run()

	log.Info("shutting down")
	cancel()
	shutdown, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	_ = srv.Shutdown(shutdown)
	select {
	case <-engineDone:
	case <-shutdown.Done():
	}
	return 0
}

// newLogger writes to syncpods.log in the settings directory (and stderr
// with --debug). The log is truncated when it grows past 2 MB.
func newLogger(dir string, debug bool) (*slog.Logger, func()) {
	path := filepath.Join(dir, "syncpods.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 2<<20 {
		_ = os.Rename(path, path+".old")
	}
	var w io.Writer = io.Discard
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		w = f
	}
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
		w = io.MultiWriter(w, os.Stderr)
	}
	log := slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
	return log, func() {
		if f != nil {
			f.Close()
		}
	}
}
