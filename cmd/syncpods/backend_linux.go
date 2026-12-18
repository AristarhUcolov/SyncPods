//go:build linux

package main

import (
	"log/slog"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
	"github.com/AristarhUcolov/SyncPods/internal/platform/linux"
)

func newBackend(log *slog.Logger) platform.Backend { return linux.New(log) }

func allowForeground(int) {}
