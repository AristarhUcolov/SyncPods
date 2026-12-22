package driver

import "embed"

// Windows holds the Windows driver and the scripts that install it:
//
//	windows/install-test.ps1, windows/uninstall-test.ps1
//	windows/dist/<arch>/SyncPodsAAP.inf, .sys, .cat   (arch: x64, arm64)
//
// The driver itself is not in the repository: CI builds it (job "Windows
// driver") and puts it into windows/dist before it builds SyncPods. Other
// builds carry only the scripts and windows/dist/README.md, and SyncPods then
// says that it can't install the driver itself.
//
//go:embed windows/install-test.ps1 windows/uninstall-test.ps1 windows/dist
var Windows embed.FS
