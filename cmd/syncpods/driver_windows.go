package main

import "github.com/AristarhUcolov/SyncPods/internal/platform/win"

// runDriverStep runs a step of the driver setup: SyncPods starts itself with
// administrator rights for it (Settings → SyncPods driver).
func runDriverStep(step, log string) int { return win.DriverHelper(step, log) }
