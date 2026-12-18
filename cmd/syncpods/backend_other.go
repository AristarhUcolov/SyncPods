//go:build !windows && !linux

package main

import (
	"log/slog"
	"os/exec"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/demo"
)

// Other systems (macOS, BSD) only run the demo: AirPods already work
// natively on macOS.
func newBackend(log *slog.Logger) platform.Backend {
	d := demo.New(log)
	d.OpenURLFunc = func(url string) error { return exec.Command("open", url).Start() }
	return d
}

func allowForeground(int) {}
