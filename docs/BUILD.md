# Building SyncPods · Сборка SyncPods

[English](#english) · [Русский](#русский)

---

## English

<sub><a href="#русский">Русский ↓</a></sub>

SyncPods is one Go program with three faces: a Windows app, a Linux app and
the core of the Android app. The interface is a web page embedded in the
binary, so the Windows and Linux builds need nothing but Go.

### Requirements

| Target | You need |
|---|---|
| Windows, Linux | [Go](https://go.dev/dl/) 1.26 or newer. No C compiler: both builds are pure Go and cross-compile from any system. |
| Android | Go, plus JDK 17, the Android SDK (platform 35) and the Android NDK (r26 or newer). Android Studio installs the SDK and NDK. |

### Try it without AirPods

```sh
go run ./cmd/syncpods --demo
```

Demo mode simulates AirPods Pro: battery, ear detection, the case pop-up,
noise control. Handy for working on the interface.

### Windows and Linux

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

The Windows build carries the SyncPods driver only when
`driver/windows/dist` has it; CI puts it there (see
[`driver/windows/dist/README.md`](../driver/windows/dist/README.md)). Without
it, SyncPods points to the driver of the release instead.

#### Installing on Linux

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

### Android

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

#### Signed release APK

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

### Continuous integration and releases

`.github/workflows/build.yml` checks formatting, runs `go vet` for all
systems, the unit tests and a syntax check of the interface scripts, then
builds the Windows driver, the Windows executables (they carry the driver:
see [DRIVER.md](DRIVER.md)), Linux archives (binary + installer) and the
Android APK as workflow artifacts. The driver also comes as a zip of its own,
for installing by hand, and as the cabinets Microsoft needs to sign it
(`driver-attestation`: see [DRIVER.md](DRIVER.md#a-signed-release)).

Pushing a tag such as `v1.2.3` also publishes a GitHub release with all of
them but the cabinets. For a signed release APK, add these repository secrets:
`ANDROID_KEYSTORE_BASE64` (`base64 -w0 release.jks`),
`ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`.
Without them CI builds only the debug APK, signed with a key that each CI
run makes anew, so Android can't install one such build over another.

### Tests

```sh
go vet ./... && go test ./...
GOOS=windows go vet ./...
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet ./mobile
```

The tests cover the AirPods protocol parsers, BLE advertisements, the
engine, the Linux parsers, the update check and the translations (both
languages must have the same keys and placeholders, and every key the
interface uses must exist).

### Command-line options

| Option | Meaning |
|---|---|
| `--demo` | simulated AirPods, no Bluetooth |
| `--minimized` | start in the tray (used at login) |
| `--browser` | show the interface in the web browser |
| `--debug` | verbose log (AirPods packets in hex) and developer tools |
| `--port N` | fixed port for the local interface server (default: random) |
| `--config DIR` | settings folder |
| `--version` | print the version |
| `--status` | print the battery from the running SyncPods and exit (see [Status bars](#status-bars)) |
| `--format F` | with `--status`: `text` (default), `json` or `waybar` |
| `--follow` | with `--status`: keep running and print a new line on every change |
| `--driver-setup STEP` | used by SyncPods itself, with `--driver-log`: one step of the driver setup, run with administrator rights ([DRIVER.md](DRIVER.md)) |

Settings, the battery history and the log (`syncpods.log`) live in
`%AppData%\SyncPods` on Windows and `~/.config/syncpods` on Linux. On
Android the log is in the app's private files; read it live with
`adb logcat -s GoLog`.

### Status bars

`syncpods --status` asks the running SyncPods for the battery and prints it
on one line, as in the tray: `L 92% · R 87% · Case 64% ⚡`. The line is empty
while no AirPods are connected, so a bar hides it. With `--follow` it keeps
running and prints a new line whenever something changes, and it doesn't
keep the app busy the way an open window does. `--format json` prints
everything for scripts: levels, charging, how many AirPods are in your ears,
the noise control mode and the time left. `--format waybar` prints what a
waybar custom module reads.

waybar (add `"custom/airpods"` to one of the module lists):

```json
"custom/airpods": {
    "exec": "syncpods --status --format waybar --follow",
    "return-type": "json",
    "format": "🎧 {}",
    "on-click": "syncpods"
}
```

The tooltip lists every part, `{percentage}` is the emptier AirPod, and the
classes `connected`, `charging`, `low` and the noise control mode (`anc`,
`transparency`, `adaptive`, `off`) are there for your style sheet. A click
opens the SyncPods window.

polybar:

```ini
[module/airpods]
type = custom/script
exec = syncpods --status --follow
tail = true
click-left = syncpods
```

It works on Windows too, for scripts: the output goes to the console or pipe
SyncPods was started from.

### Project layout

```
cmd/syncpods/        desktop app: startup, Windows windows (WebView2), Linux window
internal/core/       engine: devices, battery, ear detection, settings, commands
internal/aap/        AirPods control protocol (L2CAP PSM 0x1001)
internal/att/        Attribute Protocol client for the hearing settings (L2CAP PSM 0x1F)
internal/ble/        BLE proximity messages, private address resolution
internal/models/     AirPods and Beats models and what each supports
internal/platform/   system backends: win/ (WinRT), linux/ (BlueZ, MPRIS,
                     PipeWire/PulseAudio, notifications), demo/
internal/server/     local HTTP + server-sent events for the interface
internal/ui/web/     the interface (HTML, CSS, JavaScript), embedded
internal/i18n/       English and Russian texts
internal/tray/       tray icon and menu
internal/instance/   single instance: a second launch opens the first one
internal/update/     asks GitHub for the newest release, only when the user checks
internal/assets/     icons
mobile/              Go core for Android (gomobile)
android/             Android app (Kotlin, WebView)
driver/              the drivers SyncPods carries and installs (Go package, embeds windows/)
driver/windows/      Windows kernel driver for the AirPods control channel (KMDF, C)
packaging/linux/     menu entry, icon, installer
tools/genicons/      draws every icon; also writes the Windows resources
docs/                this file and the protocol notes
```

`go run ./tools/genicons` redraws the icons (`internal/assets`, the Linux
icon and the Android launcher icons) and the Windows resource files
(`cmd/syncpods/rsrc_windows_*.syso`: icon, version, manifest).

### Adding a language

1. Copy `internal/i18n/locales/en.json` to `<code>.json` and translate it.
2. Add the code to `Languages` in `internal/i18n/i18n.go`.
3. Run `go test ./internal/i18n`: it reports missing keys and placeholders.

---

## Русский

<sub><a href="#english">English ↑</a></sub>

SyncPods — одна программа на Go в трёх обличьях: приложение для Windows,
приложение для Linux и ядро приложения для Android. Интерфейс — веб-страница,
встроенная в программу, поэтому для сборки под Windows и Linux нужен только Go.

### Что нужно

| Цель | Что нужно |
|---|---|
| Windows, Linux | [Go](https://go.dev/dl/) 1.26 или новее. Компилятор C не нужен: обе сборки на чистом Go и собираются с любой системы. |
| Android | Go, а также JDK 17, Android SDK (platform 35) и Android NDK (r26 или новее). SDK и NDK ставит Android Studio. |

### Попробовать без AirPods

```sh
go run ./cmd/syncpods --demo
```

Демо-режим имитирует AirPods Pro: заряд, датчики уха, окно при открытии
кейса, управление шумом. Удобно для работы над интерфейсом.

### Windows и Linux

```sh
sh build.sh              # Windows и Linux, amd64 и arm64, в папку dist/
sh build.sh linux        # только Linux
sh build.sh windows      # только Windows
VERSION=1.2.3 sh build.sh
```

На Windows без POSIX-оболочки:

```powershell
.\build.ps1                  # dist\SyncPods-windows-amd64.exe и -arm64.exe
.\build.ps1 -Version 1.2.3
.\build.ps1 -Run             # собрать для этого ПК и запустить демо
```

То же вручную:

```sh
# Windows (флаг GUI прячет окно консоли)
go build -trimpath -ldflags "-s -w -H windowsgui" -o SyncPods.exe ./cmd/syncpods
# Linux
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o syncpods ./cmd/syncpods
```

Сборка для Windows содержит драйвер SyncPods, только если он есть в
`driver/windows/dist`; туда его кладёт CI (см.
[`driver/windows/dist/README.md`](../driver/windows/dist/README.md)). Без
него SyncPods предлагает драйвер со страницы релизов.

#### Установка на Linux

```sh
sh build.sh linux
sh packaging/linux/install.sh             # в ~/.local, root не нужен
sh packaging/linux/install.sh --uninstall
```

Установщик копирует программу в `~/.local/bin`, добавляет пункт меню и
значок и предупреждает, если нет BlueZ или звуковых утилит. Во время работы
SyncPods использует:

- **BlueZ** 5.50 или новее через D-Bus (любой дистрибутив с 2019 года);
- **PipeWire** (`wpctl`) или **PulseAudio** (`pactl`) для громкости и баланса;
- **MPRIS**, чтобы ставить плееры на паузу и продолжать (его поддерживают все
  распространённые плееры);
- браузер на Chromium (Chromium, Chrome, Edge, Brave, Vivaldi), чтобы
  показывать окно как приложение; иначе окно откроется в браузере по умолчанию;
- трей с поддержкой StatusNotifierItem (KDE, Cinnamon, XFCE, Budgie; в GNOME
  нужно расширение «AppIndicator and KStatusNotifierItem Support»).

### Android

Приложение для Android — тонкая оболочка на Kotlin (`android/`) вокруг ядра
на Go (`mobile/`), которое gomobile превращает в библиотеку Android.

1. Установите JDK 17, Android SDK и NDK. В Android Studio: *Settings →
   Languages & Frameworks → Android SDK → SDK Tools → NDK (Side by side)*.
   Задайте `ANDROID_HOME` (и `ANDROID_NDK_HOME`, если NDK лежит в другом месте).

2. Соберите ядро на Go в `android/app/libs/syncpods.aar`:

   ```sh
   sh build.sh android
   ```

   Эта команда выполняет:

   ```sh
   go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
   gomobile bind -target=android/arm64,android/amd64 -androidapi 26 \
       -javapkg=app.syncpods.core -o android/app/libs/syncpods.aar ./mobile
   ```

   Версии gomobile и gobind закреплены в `go.mod` (строки `tool`). Для
   старых 32-битных телефонов добавьте `android/arm` в `-target`.

3. Соберите APK. Либо откройте папку `android` в Android Studio и нажмите
   *Run*, либо используйте Gradle 8.11:

   ```sh
   gradle -p android assembleDebug
   adb install -r android/app/build/outputs/apk/debug/app-debug.apk
   ```

   Чтобы получить Gradle wrapper: `gradle -p android wrapper --gradle-version 8.11.1`,
   затем `android/gradlew assembleDebug`.

#### Подписанный APK для релиза

Создайте ключ один раз и храните его надёжно: каждое обновление должно быть
подписано им же:

```sh
keytool -genkeypair -v -keystore release.jks -keyalg RSA -keysize 4096 -validity 10000 -alias syncpods
```

Затем:

```sh
export SYNCPODS_KEYSTORE=$PWD/release.jks SYNCPODS_KEY_ALIAS=syncpods
export SYNCPODS_KEYSTORE_PASSWORD=... SYNCPODS_KEY_PASSWORD=...
VERSION=1.2.3 gradle -p android assembleRelease
```

### Непрерывная интеграция и релизы

`.github/workflows/build.yml` проверяет форматирование, запускает `go vet`
для всех систем, юнит-тесты и проверку синтаксиса скриптов интерфейса, а затем
собирает драйвер для Windows, программы для Windows (они содержат драйвер: см.
[DRIVER.md](DRIVER.md#русский)), архивы для Linux (программа + установщик) и
APK для Android как артефакты сборки. Драйвер выходит и отдельным zip для
установки вручную, и CAB-архивами, которые нужны Microsoft для подписи
(`driver-attestation`: см. [DRIVER.md](DRIVER.md#подписанный-выпуск)).

Тег вида `v1.2.3` вдобавок публикует релиз на GitHub со всеми этими файлами,
кроме CAB-архивов.
Для подписанного APK добавьте секреты репозитория:
`ANDROID_KEYSTORE_BASE64` (`base64 -w0 release.jks`),
`ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` и `ANDROID_KEY_PASSWORD`.
Без них CI собирает только отладочный APK, подписанный ключом, который каждый
запуск CI создаёт заново, поэтому Android не может установить одну такую
сборку поверх другой.

### Тесты

```sh
go vet ./... && go test ./...
GOOS=windows go vet ./...
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet ./mobile
```

Тесты проверяют разбор протокола AirPods, BLE-трансляции, движок, разбор
данных Linux, проверку обновлений и переводы (в обоих языках должны быть
одинаковые ключи и подстановки, а каждый ключ, который использует интерфейс,
должен существовать).

### Параметры командной строки

| Параметр | Значение |
|---|---|
| `--demo` | имитация AirPods, без Bluetooth |
| `--minimized` | запуск в трее (используется при входе в систему) |
| `--browser` | показывать интерфейс в браузере |
| `--debug` | подробный журнал (пакеты AirPods в hex) и инструменты разработчика |
| `--port N` | постоянный порт локального сервера интерфейса (по умолчанию случайный) |
| `--config DIR` | папка настроек |
| `--version` | вывести версию |
| `--status` | вывести заряд из запущенного SyncPods и выйти (см. [Панели состояния](#панели-состояния)) |
| `--format F` | вместе с `--status`: `text` (по умолчанию), `json` или `waybar` |
| `--follow` | вместе с `--status`: не выходить и печатать новую строку при каждом изменении |
| `--driver-setup ШАГ` | использует сам SyncPods, вместе с `--driver-log`: один шаг установки драйвера, с правами администратора ([DRIVER.md](DRIVER.md#русский)) |

Настройки, история заряда и журнал (`syncpods.log`) хранятся в
`%AppData%\SyncPods` на Windows и в `~/.config/syncpods` на Linux. На Android
журнал лежит в личных файлах приложения; смотреть его в реальном времени:
`adb logcat -s GoLog`.

### Панели состояния

`syncpods --status` спрашивает у запущенного SyncPods заряд и печатает его
одной строкой, как в трее: `Л 92% · П 87% · Кейс 64% ⚡`. Пока AirPods не
подключены, строка пустая, и панель её прячет. С `--follow` команда не
выходит и печатает новую строку при каждом изменении, причём не загружает
приложение так, как открытое окно. `--format json` выводит всё для скриптов:
уровни, зарядку, сколько наушников в ушах, режим шумоподавления и оставшееся
время. `--format waybar` выводит то, что читает модуль waybar.

waybar (добавьте `"custom/airpods"` в один из списков модулей):

```json
"custom/airpods": {
    "exec": "syncpods --status --format waybar --follow",
    "return-type": "json",
    "format": "🎧 {}",
    "on-click": "syncpods"
}
```

В подсказке перечислены все части, `{percentage}` — заряд более разряженного
наушника, а классы `connected`, `charging`, `low` и режим шумоподавления
(`anc`, `transparency`, `adaptive`, `off`) можно использовать в стилях.
Щелчок открывает окно SyncPods.

polybar:

```ini
[module/airpods]
type = custom/script
exec = syncpods --status --follow
tail = true
click-left = syncpods
```

На Windows команда тоже работает, для скриптов: вывод идёт в консоль или
канал, из которого запустили SyncPods.

### Структура проекта

```
cmd/syncpods/        приложение для ПК: запуск, окна Windows (WebView2), окно Linux
internal/core/       движок: устройства, заряд, датчики уха, настройки, команды
internal/aap/        протокол управления AirPods (L2CAP PSM 0x1001)
internal/att/        клиент Attribute Protocol для настроек слуха (L2CAP PSM 0x1F)
internal/ble/        BLE-сообщения о близости, распознавание приватных адресов
internal/models/     модели AirPods и Beats и что поддерживает каждая
internal/platform/   системные части: win/ (WinRT), linux/ (BlueZ, MPRIS,
                     PipeWire/PulseAudio, уведомления), demo/
internal/server/     локальный HTTP + server-sent events для интерфейса
internal/ui/web/     интерфейс (HTML, CSS, JavaScript), встроенный в программу
internal/i18n/       тексты на английском и русском
internal/tray/       значок и меню в трее
internal/instance/   один экземпляр: повторный запуск открывает уже запущенный
internal/update/     спрашивает GitHub о новой версии, только когда пользователь проверяет
internal/assets/     значки
mobile/              ядро на Go для Android (gomobile)
android/             приложение для Android (Kotlin, WebView)
driver/              драйверы, которые SyncPods содержит и устанавливает (пакет Go, встраивает windows/)
driver/windows/      драйвер ядра Windows для канала управления AirPods (KMDF, C)
packaging/linux/     пункт меню, значок, установщик
tools/genicons/      рисует все значки; также пишет ресурсы Windows
docs/                этот файл и заметки о протоколах
```

`go run ./tools/genicons` перерисовывает значки (`internal/assets`, значок для
Linux и значки запуска Android) и файлы ресурсов Windows
(`cmd/syncpods/rsrc_windows_*.syso`: значок, версия, манифест).

### Добавить язык

1. Скопируйте `internal/i18n/locales/en.json` в `<код>.json` и переведите.
2. Добавьте код в `Languages` в `internal/i18n/i18n.go`.
3. Запустите `go test ./internal/i18n`: тест покажет недостающие ключи и подстановки.
