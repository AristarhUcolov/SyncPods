//go:build !windows

package main

// attachConsole is needed only on Windows, where SyncPods is a GUI program.
func attachConsole() {}
