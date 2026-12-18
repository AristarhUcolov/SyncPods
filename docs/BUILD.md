# Building SyncPods

SyncPods is one Go program with three faces: a Windows app, a Linux app and
the core of the Android app. The interface is a web page embedded in the
binary, so the Windows and Linux builds need nothing but Go.

## Requirements

| Target | You need |
|---|---|
| Windows, Linux | [Go](https://go.dev/dl/) 1.26 or newer. No C compiler: both builds are pure Go and cross-compile from any system. |
| Android | Go, plus JDK 17, the Android SDK (platform 35) and the Android NDK (r26 or newer). Android Studio installs the SDK and NDK. |

## Try it without AirPods

```sh
go run ./cmd/syncpods --demo
```

Demo mode simulates AirPods Pro: battery, ear detection, the case pop-up,
noise control. Handy for working on the interface.

## Windows and Linux

```sh
sh build.sh              # Windows and Linux, amd64 and arm64, into dist/
sh build.sh linux        # Linux only
sh build.sh windows      # Windows only
VERSION=1.2.3 sh build.sh
```

On Windows without a POSIX shell:

```powershell
.\build.ps1                  # dist\SyncPods-windows-amd64.exe and -arm64.exe
.\build.ps1 -Version 1.2.3
.\build.ps1 -Run             # build for this PC and start the demo
```

The same by hand:

```sh
# Windows (the GUI flag hides the console window)
go build -trimpath -ldflags "-s -w -H windowsgui" -o SyncPods.exe ./cmd/syncpods
# Linux
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o syncpods ./cmd/syncpods
```

### Installing on Linux

```sh
sh build.sh linux
sh packaging/linux/install.sh             # into ~/.local, no root needed
sh packaging/linux/install.sh --uninstall
```

The installer copies the binary to `~/.local/bin`, adds the menu entry and
icon, and warns when BlueZ or the audio tools are missing. At run time
SyncPods uses:

- **BlueZ** 5.50 or newer over D-Bus (any distribution from 2019 on);
- **PipeWire** (`wpctl`) or **PulseAudio** (`pactl`) for volume and balance;
- **MPRIS** to pause and resume players (all common players support it);
- a Chromium-based browser (Chromium, Chrome, Edge, Brave, Vivaldi) to show
  the window as an app; otherwise the default browser opens it;
- a tray that supports StatusNotifierItem (KDE, Cinnamon, XFCE, Budgie;
  GNOME needs the "AppIndicator and KStatusNotifierItem Support" extension).

## Android

The Android app is a thin Kotlin shell (`android/`) around the Go core
(`mobile/`), which gomobile turns into an Android library.

1. Install JDK 17, the Android SDK and the NDK. In Android Studio: *Settings →
   Languages & Frameworks → Android SDK → SDK Tools → NDK (Side by side)*.
   Set `ANDROID_HOME` (and `ANDROID_NDK_HOME` if the NDK is elsewhere).

2. Build the Go core into `android/app/libs/syncpods.aar`:

   ```sh
   sh build.sh android
   ```

   which runs:

   ```sh
   go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
   gomobile bind -target=android/arm64,android/amd64 -androidapi 26 \
       -javapkg=app.syncpods.core -o android/app/libs/syncpods.aar ./mobile
   ```

   gomobile and gobind come in the versions pinned by `go.mod` (its `tool`
   lines). Add `android/arm` to `-target` for old 32-bit phones.

3. Build the APK. Either open the `android` folder in Android Studio and press
   *Run*, or use Gradle 8.11:

   ```sh
   gradle -p android assembleDebug
   adb install -r android/app/build/outputs/apk/debug/app-debug.apk
   ```

   To get a Gradle wrapper instead: `gradle -p android wrapper --gradle-version 8.11.1`,
   then `android/gradlew assembleDebug`.

### Signed release APK

Create a key once and keep it safe; every update must be signed with it:

```sh
keytool -genkeypair -v -keystore release.jks -keyalg RSA -keysize 4096 -validity 10000 -alias syncpods
```

Then:

```sh
export SYNCPODS_KEYSTORE=$PWD/release.jks SYNCPODS_KEY_ALIAS=syncpods
export SYNCPODS_KEYSTORE_PASSWORD=... SYNCPODS_KEY_PASSWORD=...
VERSION=1.2.3 gradle -p android assembleRelease
```

## Continuous integration and releases

`.github/workflows/build.yml` checks formatting, runs `go vet` for all
systems, the unit tests and a syntax check of the interface scripts, then
builds the Windows executables, Linux archives (binary + installer) and
the Android APK as workflow artifacts.

Pushing a tag such as `v1.2.3` also publishes a GitHub release with all of
them. For a signed release APK, add these repository secrets:
`ANDROID_KEYSTORE_BASE64` (`base64 -w0 release.jks`),
`ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`.
Without them CI still builds the debug APK.

## Tests

```sh
go vet ./... && go test ./...
GOOS=windows go vet ./...
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet ./mobile
```

The tests cover the AirPods protocol parsers, BLE advertisements, the
engine, the Linux parsers and the translations (both languages must have
the same keys and placeholders, and every key the interface uses must exist).

## Command-line options

| Option | Meaning |
|---|---|
| `--demo` | simulated AirPods, no Bluetooth |
| `--minimized` | start in the tray (used at login) |
| `--browser` | show the interface in the web browser |
| `--debug` | verbose log (AirPods packets in hex) and developer tools |
| `--port N` | fixed port for the local interface server (default: random) |
| `--config DIR` | settings folder |
| `--version` | print the version |

Settings and the log (`syncpods.log`) live in `%AppData%\SyncPods` on
Windows and `~/.config/syncpods` on Linux. On Android the log is in the
app's private files; read it live with `adb logcat -s GoLog`.

## Project layout

```
cmd/syncpods/        desktop app: startup, Windows windows (WebView2), Linux window
internal/core/       engine: devices, battery, ear detection, settings, commands
internal/aap/        AirPods control protocol (L2CAP PSM 0x1001)
internal/ble/        BLE proximity messages, private address resolution
internal/models/     AirPods and Beats models and what each supports
internal/platform/   system backends: win/ (WinRT), linux/ (BlueZ, MPRIS,
                     PipeWire/PulseAudio, notifications), demo/
internal/server/     local HTTP + server-sent events for the interface
internal/ui/web/     the interface (HTML, CSS, JavaScript), embedded
internal/i18n/       English and Russian texts
internal/tray/       tray icon and menu
internal/instance/   single instance: a second launch opens the first one
internal/assets/     icons
mobile/              Go core for Android (gomobile)
android/             Android app (Kotlin, WebView)
packaging/linux/     menu entry, icon, installer
tools/genicons/      draws every icon; also writes the Windows resources
docs/                this file and the protocol notes
```

`go run ./tools/genicons` redraws the icons (`internal/assets`, the Linux
icon and the Android launcher icons) and the Windows resource files
(`cmd/syncpods/rsrc_windows_*.syso`: icon, version, manifest).

## Adding a language

1. Copy `internal/i18n/locales/en.json` to `<code>.json` and translate it.
2. Add the code to `Languages` in `internal/i18n/i18n.go`.
3. Run `go test ./internal/i18n`: it reports missing keys and placeholders.
