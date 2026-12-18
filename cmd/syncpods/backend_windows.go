//go:build windows

package main

import (
	"log/slog"

	"golang.org/x/sys/windows"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/win"
)

func newBackend(log *slog.Logger) platform.Backend { return win.New(log) }

var procAllowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// allowForeground lets the running instance bring its window to the front
// when a second launch asks it to.
func allowForeground(pid int) {
	procAllowSetForegroundWindow.Call(uintptr(pid))
}
