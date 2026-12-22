<p align="center">
  <img src="packaging/linux/syncpods.png" width="112" alt="SyncPods icon">
</p>

<h1 align="center">SyncPods</h1>

<p align="center">
  <b>AirPods feel at home on Windows, Linux and Android.</b><br>
  <b>AirPods как дома — на Windows, Linux и Android.</b>
</p>

<p align="center">
  <a href="#english">English</a> · <a href="#русский">Русский</a> · <a href="https://github.com/AristarhUcolov/SyncPods/releases/latest">Download · Скачать</a>
</p>

---

## English

<sub><a href="#русский">Русский ↓</a></sub>

Battery, ear detection, noise control and the case pop-up, in an iPhone-style app. Free and open source, for good.

<p align="center">
  <img src="docs/screenshots/en/home.png" width="860" alt="SyncPods: battery of each AirPod and the case, noise control and quick settings">
</p>

<p align="center">
  <img src="docs/screenshots/en/popup.png" height="380" alt="Case pop-up, like on an iPhone">
  <img src="docs/screenshots/en/android-home.png" height="380" alt="SyncPods on Android">
  <img src="docs/screenshots/en/android-noise.png" height="380" alt="Noise control on Android">
</p>

<p align="center">
  <img src="docs/screenshots/en/noise.png" width="49%" alt="Noise control in the light theme">
  <img src="docs/screenshots/en/battery.png" width="49%" alt="Battery page with the battery history">
</p>

On an iPhone, AirPods show their battery when you open the case, pause the
music when you take one out and switch noise cancellation with a tap. On
other systems they are plain Bluetooth headphones, and most apps that fix
this are paid. SyncPods does it for free on all three systems, from one
codebase in Go.

### Highlights

- **Case pop-up**, like on an iPhone: open the case near your computer or phone and see both AirPods and the case.
- **Battery** of each AirPod and the case in the tray, the app and notifications, with low-battery alerts, a chart of the last day or week and about how long they'll last; a home screen widget on Android, a line for waybar or polybar on Linux ([how to set it up](docs/BUILD.md#status-bars)). Exact to the percent, on Windows too once you enter your AirPods' key code from Linux or Android ([see below](#why-some-boxes-are-empty)).
- **Ear detection**: music pauses when you take an AirPod out and resumes when you put it back.
- **Noise control**: Off, Noise Cancellation, Transparency, Adaptive, also from the tray, and on Android from the notification and a Quick Settings tile; Conversation Awareness, Personalized Volume, noise cancellation with one AirPod.\*
- **Customization**: rename your AirPods, choose the modes press-and-hold cycles through, press speed, volume swipe, microphone side, a press to mute or hang up during calls, case sounds, tone volume.\*
- **Recent firmware features**: the AirPods' own equalizer (bass, mids, treble), Optimized Charge Limit and sleep detection.\*
- **Hearing** on Linux: Hearing Aid with your audiogram, customized Transparency (amplification, balance, tone, ambient noise reduction) and Conversation Boost.\*
- **About**: exact battery, firmware, model and serial numbers.\*
- **Audio**: volume and left/right balance, background sounds (noise, ocean, rain, stream), Live Listen (your computer's or phone's microphone in your AirPods), head tracking view.\*
- **Announce**: new messages are read aloud while you wear your AirPods (Linux, Android); on Android also who is calling.
- **Head gestures** on Android: nod to answer a call, shake your head to decline.\*
- **Share audio** on Linux: listen on your AirPods and on other headphones or speakers at the same time.
- **Its own Windows driver** for noise control and the other settings, which SyncPods installs and removes by itself ([driver guide](docs/DRIVER.md)). Until Microsoft signs it, it works in Windows test mode.
- **An honest feature list** inside the app: what works on your system and what only Apple can do.
- **English and Russian**, light and dark theme, no account, no telemetry.

\* Needs the AirPods control channel: always on Linux, on Android when the phone allows it ([see below](#why-some-boxes-are-empty)), on Windows with the SyncPods driver.

### Supported headphones

- **AirPods**: 1st, 2nd and 3rd generation; AirPods 4†; AirPods 4 with Active Noise Cancellation
- **AirPods Pro**: 1st generation; AirPods Pro 2 (Lightning and USB-C); AirPods Pro 3†
- **AirPods Max**: Lightning; USB-C†
- **Beats**: Powerbeats3, BeatsX, Solo3, Studio3, Powerbeats Pro, Solo Pro, Flex, Studio Buds, Fit Pro, Studio Buds+, Studio Pro†, Powerbeats Pro 2†, Solo 4†, Solo Buds†

SyncPods shows only the settings your model has. † The identifiers of these models aren't confirmed by several sources yet, so SyncPods may show them under a generic name. If you have one, tell us how it works (*Support the Project → Report a Problem*).

### Download

Get the latest version from [Releases](https://github.com/AristarhUcolov/SyncPods/releases):

| System | File | Notes |
|---|---|---|
| Windows 10 and 11 | `SyncPods-windows-amd64.exe` (`arm64` for ARM PCs) | one file, no installer. Uses WebView2, built into Windows 11 and installed with Edge on Windows 10; without it the window opens in your browser. Carries the SyncPods driver and installs it when you ask (*Settings → SyncPods driver*). |
| Windows driver | `SyncPods-<version>-windows-driver.zip` | only to install the driver by hand ([driver guide](docs/DRIVER.md#install-by-hand)): SyncPods installs it by itself. |
| Linux | `syncpods-<version>-linux-amd64.tar.gz` (or `arm64`) | unpack and run `./install.sh` (no root). Needs BlueZ. |
| Android 8.0 and newer | `SyncPods-<version>-android-debug.apk` (`…-android.apk` once releases are signed) | allow installing apps from your browser or file manager. Each test build is signed with a new key, so uninstall the previous version before installing a new one; its settings are reset. |

Or [build it yourself](docs/BUILD.md): `go run ./cmd/syncpods --demo` starts the app with simulated AirPods.

### Getting started

1. Pair the AirPods as usual in the Bluetooth settings. Pairing mode: lid open, hold the button on the back of the case (on AirPods 4, double-tap the front of the case) until the light flashes white.
2. Start SyncPods. It lives in the tray (Windows, Linux) or as a quiet notification (Android) and can start with the system.
3. Open the case nearby: the pop-up shows the battery. Put the AirPods in your ears and the music follows you.

On Android, allow *Nearby devices* and notifications when asked: they are needed to see the AirPods. If the phone stops SyncPods in the background, exclude it from battery optimization. To have messages and calls announced, turn on notification access for SyncPods; if Android greys the switch out (apps installed from an APK), first open *App info → ⋮ → Allow restricted settings*.

### What works where

The same table is in the app (*Features*), with a note for each line.

✅ Works · 🧪 Beta · 🧩 With driver · 🔵 Built in · ➖ Not on this system · ❌ Apple only

🧩 Windows doesn't let apps open the AirPods control channel; SyncPods' own open driver does, and SyncPods installs it by itself (*Settings → SyncPods driver*). Until Microsoft signs it, it works only in Windows test mode: see the [driver guide](docs/DRIVER.md).

**Connection**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Automatic connection | 🔵 | 🔵 | 🔵 |
| Pop-up when the case opens | ✅ | ✅ | ✅ |
| Pairing through Apple Account | ❌ | ❌ | ❌ |
| Sync across iCloud devices | ❌ | ❌ | ❌ |
| Automatic switching between devices | ❌ | ❌ | ❌ |
| Manual switching between devices | 🔵 | ✅ | 🔵 |
| Connection settings | 🔵 | ✅ | 🔵 |

**Battery**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Battery of each AirPod | ✅ | ✅ | ✅ |
| Case battery | ✅ | ✅ | ✅ |
| Low battery notifications | ✅ | ✅ | ✅ |
| Exact percentage | 🧪 | ✅ | 🧪 |
| Optimized charging | 🧩 | 🧪 | 🧪 |
| Battery widget | ✅ | ✅ | ✅ |
| Battery history and time left | ✅ | ✅ | ✅ |

**Customization**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Rename AirPods | ➖ | ✅ | 🧪 |
| Press and hold actions | 🔵 | 🔵 | 🔵 |
| Choose press-and-hold modes | 🧩 | ✅ | 🧪 |
| Press speed, hold and swipe duration | 🧩 | 🧪 | 🧪 |
| Swipe volume control on/off | 🧩 | 🧪 | 🧪 |
| Turn ear detection on or off | 🧩 | 🧪 | 🧪 |
| Charging case sounds | 🧩 | 🧪 | 🧪 |
| Tone volume | 🧩 | 🧪 | 🧪 |

**Playback**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Play, pause and skip | 🔵 | 🔵 | 🔵 |
| Volume control | 🔵 | 🔵 | 🔵 |
| Ear detection | ✅ | ✅ | ✅ |
| Auto-pause when removed | ✅ | ✅ | ✅ |
| Auto-resume when put back | ✅ | ✅ | ✅ |
| Using one AirPod | 🔵 | 🔵 | 🔵 |
| Apple Music | 🔵 | 🔵 | 🔵 |
| Equalizer in the AirPods | 🧩 | 🧪 | 🧪 |
| Pause when falling asleep | 🧩 | 🧪 | 🧪 |

**Noise Control and Hearing**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Active Noise Cancellation | 🧩 | ✅ | 🧪 |
| Transparency mode | 🧩 | ✅ | 🧪 |
| Adaptive Audio | 🧩 | ✅ | 🧪 |
| Noise control without opening the app | 🧩 | ✅ | 🧪 |
| Conversation Awareness | 🧩 | ✅ | 🧪 |
| Noise cancellation with one AirPod | 🧩 | ✅ | 🧪 |
| Personalized Volume | 🧩 | ✅ | 🧪 |
| Loud Sound Reduction | 🔵 | 🔵 | 🔵 |
| Hearing Test | ❌ | ❌ | ❌ |
| Hearing Aid | ➖ | 🧪 | ➖ |
| Live Listen | 🧪 | 🧪 | 🧪 |
| Conversation Boost | ➖ | 🧪 | ➖ |
| Customized Transparency | ➖ | 🧪 | ➖ |

**Spatial Audio**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Spatial Audio | ❌ | ❌ | ❌ |
| Personalized Spatial Audio | ❌ | ❌ | ❌ |
| Head tracking data | 🧩 | 🧪 | 🧪 |
| Dolby Atmos | 🔵 | 🔵 | 🔵 |
| Adaptive EQ | 🔵 | 🔵 | 🔵 |

**Siri and Assistants**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Siri and "Hey Siri" | ❌ | ❌ | ❌ |
| Voice assistant | 🔵 | 🔵 | 🔵 |
| Announce calls | ➖ | ➖ | 🧪 |
| Announce notifications | ➖ | 🧪 | 🧪 |

**Calls and Microphone**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Answer and end calls | 🔵 | 🔵 | 🔵 |
| Mute or hang up with a press | 🧩 | 🧪 | 🧪 |
| Microphone | 🔵 | 🔵 | 🔵 |
| Choose the microphone: left, right or automatic | 🧩 | 🧪 | 🧪 |
| Noise reduction in calls | 🔵 | 🔵 | 🔵 |
| Voice Isolation | ❌ | ❌ | ❌ |
| FaceTime | ❌ | ❌ | ❌ |
| Head gestures (nod to answer) | ➖ | ➖ | 🧪 |
| Live Translation | ❌ | ❌ | ❌ |

**Find My**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Find My | ❌ | ❌ | ❌ |
| Precision Finding | ❌ | ❌ | ❌ |
| Left-behind alerts | ❌ | ❌ | ❌ |
| Last seen | ✅ | ✅ | ✅ |

**Apple Ecosystem**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Share audio | ➖ | 🧪 | ➖ |
| Apple Watch, iPad, Mac, Apple TV, Vision Pro | ❌ | ❌ | ❌ |
| All settings in one place | ✅ | ✅ | ✅ |

**Accessibility**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Left/right balance | ✅ | ✅ | 🔵 |
| Mono audio | 🔵 | 🔵 | 🔵 |
| Background sounds | ✅ | ✅ | ✅ |
| Headphone Accommodations | ❌ | ❌ | ❌ |

**Health and Fitness**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Health, heart rate and Fitness | ❌ | ❌ | ❌ |

**Maintenance**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Firmware version | 🧩 | ✅ | 🧪 |
| Firmware updates | ❌ | ❌ | ❌ |
| Reset instructions | ✅ | ✅ | ✅ |
| Reconnect | 🔵 | ✅ | 🔵 |

**Everyday Use**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Bluetooth headset | 🔵 | 🔵 | 🔵 |
| Music, video and games | 🔵 | 🔵 | 🔵 |
| Video calls | 🔵 | 🔵 | 🔵 |
| Third-party apps | 🔵 | 🔵 | 🔵 |

#### Why some boxes are empty

- **Windows** gives apps Bluetooth Low Energy and RFCOMM, but not Bluetooth Classic L2CAP, the channel AirPods use for their settings. Everything that comes from the AirPods' broadcasts works: battery, ear detection, auto-pause, the pop-up. The [SyncPods driver](docs/DRIVER.md) opens that channel on Windows too: tested with AirPods 4 (ANC), noise control, head tracking and the other settings work. SyncPods installs it by itself; until Microsoft signs it, it needs Windows test mode. Settings changed once on Linux, Android or an Apple device stay stored in the AirPods. The broadcasts carry the exact battery encrypted with your AirPods' keys, which only that channel hands out: copy the key code in SyncPods on Linux or Android (*Devices → AirPods Keys*) and enter it on Windows to get exact percentages there.
- **Android** has no public API for that channel. SyncPods uses a hidden one. Without root it opens on Android 17, on Pixel phones with the March 2026 update of Android 16 and the latest Google Play system update, and on OnePlus, OPPO and realme phones with Android 16; older versions usually need root. SyncPods tries and tells you plainly; everything else works either way.
- **Hearing Aid, customized Transparency and Conversation Boost** are shared by the AirPods only with Apple devices. On Linux the computer can present itself as one: add `DeviceID = bluetooth:004C:0000:0000` to the `[General]` section of `/etc/bluetooth/main.conf` and restart Bluetooth (SyncPods shows this hint when it is needed). Other Bluetooth devices may then also see the computer as an Apple device, and AirPods may disconnect now and then in this mode; remove the line to undo. On Android it takes root hooks, which SyncPods doesn't use.
- **Apple only**: features that live in iCloud, iOS or Apple's servers (Apple Account pairing, automatic switching, Find My, Siri, Health, firmware updates, Live Translation, Apple's spatial audio) do not exist outside Apple devices. No app can bring them.

### Sound quality

SyncPods never touches the audio stream, so it adds no delay and no loss. Quality depends on the Bluetooth codec: AirPods support SBC and AAC, and an iPhone uses AAC. You can have it too:

- **Windows 11** uses AAC with AirPods automatically (Windows 10 only has SBC). For music pick the stereo output (“Headphones”), not the hands-free “Headset”, which is meant for calls.
- **Linux**: PipeWire uses AAC when built with AAC (fdk-aac) support. Choose the “High Fidelity Playback (A2DP Sink)” profile with the AAC codec.
- **Android** picks AAC for AirPods on most phones; check *Developer options → Bluetooth audio codec*.

### Troubleshooting

- **Windows warns about an unknown publisher.** SyncPods isn't code-signed yet: certificates cost money. Choose *More info → Run anyway*, or build it yourself.
- **Android won't install a new version.** Test builds are signed with a new key each time: uninstall the old version first.
- **No pop-up when the case opens.** Turn on Bluetooth and, in *Devices → Detection*, *Scan for AirPods* and *Pop-up When the Case Opens*; on Android also allow *Nearby devices*. *Preview the pop-up* in the same place shows it without AirPods. If the pop-up appears only right next to the computer or phone, move *Detection range* toward *Far*.
- **Android shows no battery, or the wrong model.** Open *Devices*: under *Nearby* your AirPods should appear marked *Yours*. If a notice asks for Location, turn it on: some phones pass Bluetooth broadcasts to apps only then (SyncPods doesn't use your location). Until broadcasts arrive, SyncPods shows the one combined level the AirPods report to the phone, if the phone has it. A wrong model can be chosen under *Devices → Model*.
- **The battery moves in steps of 10%.** That is what AirPods broadcast to everyone. Exact percentages come over the control channel, or on Windows with the key code ([see above](#why-some-boxes-are-empty)).
- **Noise control and other settings are missing.** They need the AirPods control channel, which Windows offers only with the [SyncPods driver](docs/DRIVER.md) (*Settings → SyncPods driver*) and Android only on some phones ([see above](#why-some-boxes-are-empty)). The *Features* page shows what works on your system.
- **Anything else.** *Support the Project → Report a Problem* opens a GitHub report with diagnostics already added: version, system, model and firmware, without names, Bluetooth addresses or serial numbers. If you are asked for the log, it is `%AppData%\SyncPods\syncpods.log` on Windows and `~/.config/syncpods/syncpods.log` on Linux. It contains the names and Bluetooth addresses of your devices: remove them before posting it.

### Privacy and security

- No account, no telemetry, no ads. SyncPods goes online only when you click a link or press *Check* in *Settings → About SyncPods → Updates*.
- The interface is served on `127.0.0.1` only, behind a new random token at every launch that is kept in your settings folder: other computers and other users can't use it.
- The battery history stays on your device and is kept for a week.
- All of it is open source: read it, build it, check it.

### How it works

One Go core does the work: it reads the AirPods' Bluetooth broadcasts, speaks the AirPods control protocol where the system allows it, and serves the interface (HTML, CSS and JavaScript embedded in the binary). Windows shows the interface in a WebView2 window, Linux in an app window of your browser, Android in a WebView. The protocols are described in [docs/PROTOCOL.md](docs/PROTOCOL.md), building in [docs/BUILD.md](docs/BUILD.md).

### Credits

SyncPods is an independent implementation in Go, built on what people found out and shared openly: [LibrePods](https://github.com/kavishdevar/librepods) by Kavish Devar (the AirPods control protocol, the hearing settings, the encrypted battery and the Android approach), [OpenPods](https://github.com/adolfintel/OpenPods) and [AirPodsDesktop](https://github.com/SpriteOvO/AirPodsDesktop) (the Bluetooth broadcasts) and [furiousMAC/continuity](https://github.com/furiousMAC/continuity) (Apple Continuity messages). Thank you! Details are in [docs/PROTOCOL.md](docs/PROTOCOL.md#credits).

### Support the project

SyncPods is free and will stay free. If it saved you from buying an app, you can support its development:

- [Ko-fi](https://ko-fi.com/AristarhUcolov)
- [Buy Me a Coffee](https://buymeacoffee.com/aristarh.ucolov)
- [DonationAlerts](https://www.donationalerts.com/c/aristarh_ucolov)

**The first goal: a signed Windows driver.** For Windows to load the driver without test mode, Microsoft has to sign it, and Microsoft signs only for developers with an extended validation (EV) code signing certificate, a few hundred dollars a year. Your support pays for it, and then the driver installs in one click, with Secure Boot on ([details](docs/DRIVER.md#a-signed-release)).

Bug reports, translations and pull requests help just as much.

### License

[GNU GPL v3.0](LICENSE): you may use, study, share and change SyncPods; versions you distribute stay free and open under the same license.

AirPods, iPhone, Siri, iCloud and Find My are trademarks of Apple Inc. SyncPods is an independent project, not affiliated with, authorized or endorsed by Apple.

---

## Русский

<sub><a href="#english">English ↑</a></sub>

Заряд, датчики уха, шумоподавление и окно при открытии кейса — в приложении в стиле iPhone. Бесплатно и с открытым кодом. Навсегда.

<p align="center">
  <img src="docs/screenshots/ru/home.png" width="860" alt="SyncPods: заряд каждого наушника и кейса, управление шумом и быстрые настройки">
</p>

<p align="center">
  <img src="docs/screenshots/ru/popup.png" height="380" alt="Окно при открытии кейса, как на iPhone">
  <img src="docs/screenshots/ru/android-home.png" height="380" alt="SyncPods на Android">
  <img src="docs/screenshots/ru/android-noise.png" height="380" alt="Управление шумом на Android">
</p>

<p align="center">
  <img src="docs/screenshots/ru/noise.png" width="49%" alt="Управление шумом в светлой теме">
  <img src="docs/screenshots/ru/battery.png" width="49%" alt="Страница аккумулятора с историей заряда">
</p>

На iPhone AirPods показывают заряд при открытии кейса, ставят музыку на
паузу, когда вы вынимаете наушник, и переключают шумоподавление одним
касанием. На других системах это обычные Bluetooth-наушники, а приложения,
которые это исправляют, почти все платные. SyncPods делает это бесплатно на
всех трёх системах — на одной кодовой базе на Go.

### Возможности

- **Окно при открытии кейса**, как на iPhone: откройте кейс рядом с компьютером или телефоном и увидите оба наушника и кейс.
- **Заряд** каждого наушника и кейса — в трее, в приложении и в уведомлениях, с предупреждением о низком заряде, графиком за сутки или неделю и примерным временем работы; на Android — виджет на главном экране, на Linux — строка для waybar или polybar ([как настроить](docs/BUILD.md#панели-состояния)). С точностью до процента, и на Windows тоже — если ввести там код ключей AirPods из Linux или Android ([подробнее ниже](#почему-не-всё-работает-везде)).
- **Датчики уха**: музыка встаёт на паузу, когда вы вынимаете наушник, и продолжается, когда вставляете его обратно.
- **Управление шумом**: «Выкл.», «Шумоподавление», «Прозрачность», «Адаптивный» — в том числе из трея, а на Android из уведомления и плитки в быстрых настройках; адаптация к разговору, персонализированная громкость, шумоподавление с одним наушником.\*
- **Настройка**: переименование AirPods, выбор режимов для нажатия и удержания, скорость нажатия, громкость свайпом, выбор микрофона, выключение микрофона или завершение звонка нажатием, звуки кейса, громкость сигналов.\*
- **Возможности свежей прошивки**: собственный эквалайзер AirPods (низкие, средние, высокие), оптимизированный предел зарядки и распознавание сна.\*
- **Слух** на Linux: слуховой аппарат по вашей аудиограмме, своя настройка прозрачности (усиление, баланс, тон, подавление окружающего шума) и усиление разговора.\*
- **Об устройстве**: точный заряд, прошивка, модель и серийные номера.\*
- **Звук**: громкость и баланс левый/правый, фоновые звуки (шум, океан, дождь, ручей), Live Listen (микрофон компьютера или телефона — прямо в AirPods), отслеживание движений головы.\*
- **Чтение вслух**: новые сообщения читаются вслух, пока AirPods у вас в ушах (Linux, Android); на Android — ещё и кто звонит.
- **Жесты головой** на Android: кивните, чтобы ответить на звонок, покачайте головой, чтобы отклонить.\*
- **Общий звук** на Linux: слушайте одно и то же в AirPods и в других наушниках или колонках одновременно.
- **Собственный драйвер для Windows** для управления шумом и остальных настроек: SyncPods сам его устанавливает и удаляет ([руководство](docs/DRIVER.md#русский)). Пока драйвер не подписан Microsoft, он работает в тестовом режиме Windows.
- **Честный список функций** прямо в приложении: что работает в вашей системе и что умеет только Apple.
- **Русский и английский**, светлая и тёмная тема, без аккаунта и без телеметрии.

\* Нужен канал управления AirPods: на Linux — всегда, на Android — если телефон его разрешает ([подробнее ниже](#почему-не-всё-работает-везде)), на Windows — с драйвером SyncPods.

### Поддерживаемые наушники

- **AirPods**: 1-го, 2-го и 3-го поколения; AirPods 4†; AirPods 4 с активным шумоподавлением
- **AirPods Pro**: 1-го поколения; AirPods Pro 2 (Lightning и USB-C); AirPods Pro 3†
- **AirPods Max**: Lightning; USB-C†
- **Beats**: Powerbeats3, BeatsX, Solo3, Studio3, Powerbeats Pro, Solo Pro, Flex, Studio Buds, Fit Pro, Studio Buds+, Studio Pro†, Powerbeats Pro 2†, Solo 4†, Solo Buds†

SyncPods показывает только те настройки, которые есть у вашей модели. † Идентификаторы этих моделей пока не подтверждены несколькими источниками, поэтому SyncPods может показать их под общим названием. Если у вас такая модель, расскажите, как она работает (*Помощь проекту → Сообщить о проблеме*).

### Скачать

Последняя версия — на странице [Releases](https://github.com/AristarhUcolov/SyncPods/releases):

| Система | Файл | Примечания |
|---|---|---|
| Windows 10 и 11 | `SyncPods-windows-amd64.exe` (`arm64` для ПК на ARM) | один файл, без установки. Использует WebView2: он встроен в Windows 11 и ставится вместе с Edge в Windows 10; без него окно откроется в браузере. Содержит драйвер SyncPods и устанавливает его, когда вы попросите (*Настройки → Драйвер SyncPods*). |
| Драйвер для Windows | `SyncPods-<версия>-windows-driver.zip` | только чтобы установить драйвер вручную ([руководство](docs/DRIVER.md#установить-вручную)): SyncPods устанавливает его сам. |
| Linux | `syncpods-<версия>-linux-amd64.tar.gz` (или `arm64`) | распакуйте и запустите `./install.sh` (root не нужен). Нужен BlueZ. |
| Android 8.0 и новее | `SyncPods-<версия>-android-debug.apk` (`…-android.apk`, когда релизы станут подписанными) | разрешите установку приложений из браузера или файлового менеджера. Каждая тестовая сборка подписана новым ключом, поэтому перед установкой новой версии удалите предыдущую; её настройки сбросятся. |

Или [соберите сами](docs/BUILD.md#русский): `go run ./cmd/syncpods --demo` запускает приложение с имитацией AirPods.

### С чего начать

1. Подключите AirPods как обычно, в настройках Bluetooth. Режим сопряжения: откройте кейс и удерживайте кнопку на его задней стороне (на AirPods 4 — дважды коснитесь передней стороны кейса), пока индикатор не замигает белым.
2. Запустите SyncPods. Он живёт в трее (Windows, Linux) или в тихом уведомлении (Android) и может запускаться вместе с системой.
3. Откройте кейс рядом: появится окно с зарядом. Вставьте AirPods в уши — музыка будет следовать за вами.

На Android разрешите доступ к *устройствам поблизости* и уведомления: без них приложение не увидит AirPods. Если телефон выгружает SyncPods в фоне, отключите для него оптимизацию батареи. Чтобы SyncPods объявлял сообщения и звонки, включите для него доступ к уведомлениям; если Android не даёт включить переключатель (приложение установлено из APK), сначала откройте *О приложении → ⋮ → Разрешить ограниченные настройки*.

### Что где работает

Та же таблица есть в приложении (раздел «Возможности»), с пояснением к каждой строке.

✅ Работает · 🧪 Бета · 🧩 С драйвером · 🔵 Встроено · ➖ Нет в этой ОС · ❌ Только Apple

🧩 Windows не даёт приложениям открыть канал управления AirPods; это делает собственный открытый драйвер SyncPods, и SyncPods сам его устанавливает (*Настройки → Драйвер SyncPods*). Пока драйвер не подписан Microsoft, он работает только в тестовом режиме Windows: см. [руководство по драйверу](docs/DRIVER.md#русский).

**Подключение**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Автоматическое подключение | 🔵 | 🔵 | 🔵 |
| Окно при открытии кейса | ✅ | ✅ | ✅ |
| Привязка к Apple Account | ❌ | ❌ | ❌ |
| Синхронизация через iCloud | ❌ | ❌ | ❌ |
| Автопереключение между устройствами | ❌ | ❌ | ❌ |
| Ручное переключение между устройствами | 🔵 | ✅ | 🔵 |
| Настройки подключения | 🔵 | ✅ | 🔵 |

**Аккумулятор**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Заряд каждого наушника | ✅ | ✅ | ✅ |
| Заряд кейса | ✅ | ✅ | ✅ |
| Уведомления о низком заряде | ✅ | ✅ | ✅ |
| Точный процент | 🧪 | ✅ | 🧪 |
| Оптимизированная зарядка | 🧩 | 🧪 | 🧪 |
| Виджет заряда | ✅ | ✅ | ✅ |
| История заряда и оставшееся время | ✅ | ✅ | ✅ |

**Настройка**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Переименование AirPods | ➖ | ✅ | 🧪 |
| Действия нажатия и удержания | 🔵 | 🔵 | 🔵 |
| Выбор режимов для удержания | 🧩 | ✅ | 🧪 |
| Скорость нажатия, длительность удержания и свайпа | 🧩 | 🧪 | 🧪 |
| Вкл./выкл. громкость свайпом | 🧩 | 🧪 | 🧪 |
| Вкл./выкл. датчики уха | 🧩 | 🧪 | 🧪 |
| Звуки кейса | 🧩 | 🧪 | 🧪 |
| Громкость сигналов | 🧩 | 🧪 | 🧪 |

**Воспроизведение**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Пуск, пауза, переключение треков | 🔵 | 🔵 | 🔵 |
| Регулировка громкости | 🔵 | 🔵 | 🔵 |
| Определение положения в ухе | ✅ | ✅ | ✅ |
| Автопауза при снятии | ✅ | ✅ | ✅ |
| Автопродолжение при надевании | ✅ | ✅ | ✅ |
| Использование одного наушника | 🔵 | 🔵 | 🔵 |
| Apple Music | 🔵 | 🔵 | 🔵 |
| Эквалайзер в AirPods | 🧩 | 🧪 | 🧪 |
| Пауза при засыпании | 🧩 | 🧪 | 🧪 |

**Шумоподавление и слух**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Активное шумоподавление | 🧩 | ✅ | 🧪 |
| Режим прозрачности | 🧩 | ✅ | 🧪 |
| Адаптивный звук | 🧩 | ✅ | 🧪 |
| Режимы шума без открытия приложения | 🧩 | ✅ | 🧪 |
| Адаптация к разговору | 🧩 | ✅ | 🧪 |
| Шумоподавление с одним наушником | 🧩 | ✅ | 🧪 |
| Персонализированная громкость | 🧩 | ✅ | 🧪 |
| Снижение громких звуков | 🔵 | 🔵 | 🔵 |
| Проверка слуха | ❌ | ❌ | ❌ |
| Слуховой аппарат | ➖ | 🧪 | ➖ |
| Live Listen | 🧪 | 🧪 | 🧪 |
| Усиление разговора | ➖ | 🧪 | ➖ |
| Своя настройка прозрачности | ➖ | 🧪 | ➖ |

**Пространственное аудио**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Пространственное аудио | ❌ | ❌ | ❌ |
| Персонализированное пространственное аудио | ❌ | ❌ | ❌ |
| Данные отслеживания головы | 🧩 | 🧪 | 🧪 |
| Dolby Atmos | 🔵 | 🔵 | 🔵 |
| Адаптивный эквалайзер | 🔵 | 🔵 | 🔵 |

**Siri и ассистенты**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Siri и «Привет, Siri» | ❌ | ❌ | ❌ |
| Голосовой ассистент | 🔵 | 🔵 | 🔵 |
| Объявление звонков | ➖ | ➖ | 🧪 |
| Объявление уведомлений | ➖ | 🧪 | 🧪 |

**Звонки и микрофон**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Ответ и завершение звонков | 🔵 | 🔵 | 🔵 |
| Выключение микрофона или завершение звонка нажатием | 🧩 | 🧪 | 🧪 |
| Микрофон | 🔵 | 🔵 | 🔵 |
| Выбор микрофона: левый, правый или автоматически | 🧩 | 🧪 | 🧪 |
| Шумоподавление в звонках | 🔵 | 🔵 | 🔵 |
| Изоляция голоса | ❌ | ❌ | ❌ |
| FaceTime | ❌ | ❌ | ❌ |
| Жесты головой (кивок для ответа) | ➖ | ➖ | 🧪 |
| Живой перевод | ❌ | ❌ | ❌ |

**Локатор**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Локатор | ❌ | ❌ | ❌ |
| Точный поиск | ❌ | ❌ | ❌ |
| Уведомления о забытых AirPods | ❌ | ❌ | ❌ |
| Последнее подключение | ✅ | ✅ | ✅ |

**Экосистема Apple**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Совместное прослушивание | ➖ | 🧪 | ➖ |
| Apple Watch, iPad, Mac, Apple TV, Vision Pro | ❌ | ❌ | ❌ |
| Все настройки в одном месте | ✅ | ✅ | ✅ |

**Универсальный доступ**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Баланс левый/правый | ✅ | ✅ | 🔵 |
| Монозвук | 🔵 | 🔵 | 🔵 |
| Фоновые звуки | ✅ | ✅ | ✅ |
| Адаптация наушников | ❌ | ❌ | ❌ |

**Здоровье и фитнес**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Здоровье, пульс и Фитнес | ❌ | ❌ | ❌ |

**Обслуживание**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Версия прошивки | 🧩 | ✅ | 🧪 |
| Обновление прошивки | ❌ | ❌ | ❌ |
| Инструкция по сбросу | ✅ | ✅ | ✅ |
| Переподключение | 🔵 | ✅ | 🔵 |

**Повседневное использование**

| Функция | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Bluetooth-гарнитура | 🔵 | 🔵 | 🔵 |
| Музыка, видео и игры | 🔵 | 🔵 | 🔵 |
| Видеозвонки | 🔵 | 🔵 | 🔵 |
| Сторонние приложения | 🔵 | 🔵 | 🔵 |

#### Почему не всё работает везде

- **Windows** даёт приложениям Bluetooth Low Energy и RFCOMM, но не Bluetooth Classic L2CAP — канал, через который AirPods принимают настройки. Всё, что приходит из трансляций самих AirPods, работает: заряд, датчики уха, автопауза, окно при открытии кейса. [Драйвер SyncPods](docs/DRIVER.md#русский) открывает этот канал и на Windows: с AirPods 4 (ANC) проверены управление шумом, отслеживание головы и остальные настройки. SyncPods сам его устанавливает; пока драйвер не подписан Microsoft, нужен тестовый режим Windows. Настройки, один раз изменённые на Linux, Android или устройстве Apple, сохраняются в самих AirPods. Точный заряд AirPods передают в трансляциях в зашифрованном виде, а ключи выдают только по этому каналу: скопируйте код ключей в SyncPods на Linux или Android (*Устройства → Ключи AirPods*) и введите его на Windows — там тоже появится точный заряд.
- **Android** не даёт для этого канала открытого API. SyncPods использует скрытый. Без root он открывается на Android 17, на Pixel с мартовским обновлением Android 16 (2026) и свежим системным обновлением Google Play, а также на OnePlus, OPPO и realme с Android 16; на более старых версиях обычно нужен root. SyncPods пробует и честно сообщает результат; всё остальное работает в любом случае.
- **Слуховой аппарат, своя настройка прозрачности и усиление разговора**: эти настройки AirPods открывают только устройствам Apple. На Linux компьютер может представляться таким устройством: добавьте `DeviceID = bluetooth:004C:0000:0000` в раздел `[General]` файла `/etc/bluetooth/main.conf` и перезапустите Bluetooth (SyncPods сам подскажет, когда это нужно). После этого и другие Bluetooth-устройства могут видеть компьютер как устройство Apple, а AirPods в этом режиме иногда отключаются; чтобы отменить, удалите строку. На Android для этого нужен root-перехват, которого в SyncPods нет.
- **Только Apple**: функции, которые живут в iCloud, iOS или на серверах Apple (сопряжение через Apple Account, автопереключение, «Локатор», Siri, «Здоровье», обновление прошивки, живой перевод, пространственное аудио Apple), за пределами устройств Apple не существуют. Их не может дать ни одно приложение.

### Качество звука

SyncPods не трогает аудиопоток, поэтому не добавляет ни задержки, ни потерь. Качество зависит от Bluetooth-кодека: AirPods поддерживают SBC и AAC, а iPhone использует AAC. Его можно получить и у вас:

- **Windows 11** сама использует AAC с AirPods (в Windows 10 есть только SBC). Для музыки выбирайте стереовыход («Наушники»), а не «Головной телефон» (Hands-Free) — он предназначен для звонков.
- **Linux**: PipeWire использует AAC, если собран с поддержкой AAC (fdk-aac). Выберите профиль «High Fidelity Playback (A2DP Sink)» с кодеком AAC.
- **Android** на большинстве телефонов сам выбирает AAC для AirPods; проверить можно в *Для разработчиков → Аудиокодек для передачи через Bluetooth*.

### Если что-то не работает

- **Windows предупреждает о неизвестном издателе.** У SyncPods пока нет цифровой подписи: сертификаты платные. Нажмите *Подробнее → Выполнить в любом случае* или соберите программу сами.
- **Android не устанавливает новую версию.** Тестовые сборки каждый раз подписаны новым ключом: сначала удалите старую версию.
- **Не появляется окно при открытии кейса.** Включите Bluetooth, а в *Устройства → Обнаружение* — *Искать AirPods* и *Окно при открытии кейса*; на Android разрешите ещё доступ к *устройствам поблизости*. Кнопка *Показать окно* там же покажет его без AirPods. Если окно появляется, только когда кейс совсем рядом, сдвиньте *Дальность обнаружения* к *Далеко*.
- **Android не показывает заряд или ошибся с моделью.** Откройте *Устройства*: в разделе *Поблизости* ваши AirPods должны быть с пометкой *Ваши*. Если появилось сообщение о геолокации, включите её: некоторые телефоны передают приложениям Bluetooth-сигналы только с ней (ваше местоположение SyncPods не использует). Пока сигналов нет, SyncPods показывает общий уровень заряда, который AirPods сообщают телефону, если телефон его знает. Неверную модель можно выбрать в *Устройства → Модель*.
- **Заряд меняется шагами по 10 %.** Так AirPods сообщают заряд всем вокруг. Точные проценты приходят по каналу управления, а на Windows — с кодом ключей ([подробнее выше](#почему-не-всё-работает-везде)).
- **Нет управления шумом и других настроек.** Им нужен канал управления AirPods: в Windows он есть только с [драйвером SyncPods](docs/DRIVER.md#русский) (*Настройки → Драйвер SyncPods*), а на Android открывается только на некоторых телефонах ([подробнее выше](#почему-не-всё-работает-везде)). Раздел «Возможности» показывает, что работает в вашей системе.
- **Что-то другое.** *Помощь проекту → Сообщить о проблеме* откроет отчёт на GitHub с уже добавленной диагностикой: версия, система, модель и прошивка — без имён, Bluetooth-адресов и серийных номеров. Если попросят журнал, он лежит в `%AppData%\SyncPods\syncpods.log` на Windows и в `~/.config/syncpods/syncpods.log` на Linux. В нём есть имена и Bluetooth-адреса ваших устройств: удалите их перед публикацией.

### Приватность и безопасность

- Без аккаунта, телеметрии и рекламы. SyncPods выходит в интернет, только когда вы нажимаете на ссылку или на «Проверить» в *Настройки → О SyncPods → Обновления*.
- Интерфейс доступен только на `127.0.0.1` и защищён новым случайным токеном при каждом запуске, который хранится в вашей папке настроек: другие компьютеры и другие пользователи им воспользоваться не могут.
- История заряда хранится только на вашем устройстве, неделю.
- Весь код открыт: читайте, собирайте, проверяйте.

### Как это устроено

Всю работу делает одно ядро на Go: оно читает Bluetooth-трансляции AirPods, говорит на протоколе управления AirPods там, где система это позволяет, и отдаёт интерфейс (HTML, CSS и JavaScript, встроенные в программу). На Windows интерфейс показывается в окне WebView2, на Linux — в окне браузера в режиме приложения, на Android — во WebView. Протоколы описаны в [docs/PROTOCOL.md](docs/PROTOCOL.md#русский), сборка — в [docs/BUILD.md](docs/BUILD.md#русский).

### Благодарности

SyncPods — независимая реализация на Go, построенная на том, что люди выяснили и открыто опубликовали: [LibrePods](https://github.com/kavishdevar/librepods) (автор — Kavish Devar: протокол управления AirPods, настройки слуха, зашифрованный заряд и подход для Android), [OpenPods](https://github.com/adolfintel/OpenPods) и [AirPodsDesktop](https://github.com/SpriteOvO/AirPodsDesktop) (Bluetooth-трансляции) и [furiousMAC/continuity](https://github.com/furiousMAC/continuity) (сообщения Apple Continuity). Спасибо! Подробнее — в [docs/PROTOCOL.md](docs/PROTOCOL.md#благодарности).

### Поддержать проект

SyncPods бесплатен и останется бесплатным. Если он избавил вас от покупки платного приложения, вы можете поддержать разработку:

- [Ko-fi](https://ko-fi.com/AristarhUcolov)
- [Buy Me a Coffee](https://buymeacoffee.com/aristarh.ucolov)
- [DonationAlerts](https://www.donationalerts.com/c/aristarh_ucolov)

**Первая цель — подписанный драйвер для Windows.** Чтобы Windows загружала драйвер без тестового режима, его должна подписать Microsoft, а она подписывает только разработчикам с сертификатом подписи кода с расширенной проверкой (EV) — несколько сотен долларов в год. Ваша поддержка оплатит его, и тогда драйвер будет ставиться в один клик, с включённым Secure Boot ([подробнее](docs/DRIVER.md#подписанный-выпуск)).

Сообщения об ошибках, переводы и pull request'ы помогают не меньше.

### Лицензия

[GNU GPL v3.0](LICENSE): SyncPods можно использовать, изучать, распространять и изменять; распространяемые версии остаются свободными и открытыми под той же лицензией.

AirPods, iPhone, Siri, iCloud и «Локатор» (Find My) — товарные знаки Apple Inc. SyncPods — независимый проект, не связанный с Apple и не одобренный ею.
