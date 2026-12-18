module github.com/AristarhUcolov/SyncPods

go 1.26.0

require (
	fyne.io/systray v1.12.2
	github.com/go-ole/go-ole v1.2.6
	github.com/godbus/dbus/v5 v5.2.4
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808
	github.com/saltosystems/winrt-go v0.0.0-20261015065339-8ef619c103a3
	github.com/tc-hib/winres v0.3.1
	golang.org/x/sys v0.51.0
)

require (
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	github.com/nfnt/resize v0.0.0-20180221191011-83c6a9932646 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/mobile v0.0.0-20261210021432-8278c22f72ca // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
)

tool (
	golang.org/x/mobile/cmd/gobind
	golang.org/x/mobile/cmd/gomobile
)
