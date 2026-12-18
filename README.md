<p align="center">
  <img src="packaging/linux/syncpods.png" width="112" alt="SyncPods icon">
</p>

<h1 align="center">SyncPods</h1>

<p align="center">
  <b>AirPods feel at home on Windows, Linux and Android.</b><br>
  Battery, ear detection, noise control and the case pop-up, in an iPhone-style app.<br>
  Free and open source, for good.
</p>

<p align="center"><b>English</b> · <a href="README.ru.md">Русский</a></p>

---

On an iPhone, AirPods show their battery when you open the case, pause the
music when you take one out and switch noise cancellation with a tap. On
other systems they are plain Bluetooth headphones, and most apps that fix
this are paid. SyncPods does it for free on all three systems, from one
codebase in Go.

## Highlights

- **Case pop-up**, like on an iPhone: open the case near your computer or phone and see both AirPods and the case.
- **Battery** of each AirPod and the case in the tray, the app and notifications, with low-battery alerts; a home screen widget on Android. Exact to the percent, on Windows too once you enter your AirPods' key code from Linux or Android ([see below](#why-some-boxes-are-empty)).
- **Ear detection**: music pauses when you take an AirPod out and resumes when you put it back.
- **Noise control**: Off, Noise Cancellation, Transparency, Adaptive; Conversation Awareness, Personalized Volume, noise cancellation with one AirPod.\*
- **Customization**: rename your AirPods, choose the modes press-and-hold cycles through, press speed, volume swipe, microphone side, a press to mute or hang up during calls, case sounds, tone volume.\*
- **Recent firmware features**: the AirPods' own equalizer (bass, mids, treble), Optimized Charge Limit and sleep detection.\*
- **Hearing** on Linux: Hearing Aid with your audiogram, customized Transparency (amplification, balance, tone, ambient noise reduction) and Conversation Boost.\*
- **About**: exact battery, firmware, model and serial numbers.\*
- **Audio**: volume and left/right balance, background sounds (noise, ocean, rain, stream), Live Listen (your computer's or phone's microphone in your AirPods), head tracking view.\*
- **Announce**: new messages are read aloud while you wear your AirPods (Linux, Android); on Android also who is calling.
- **Head gestures** on Android: nod to answer a call, shake your head to decline.\*
- **Share audio** on Linux: listen on your AirPods and on other headphones or speakers at the same time.
- **An honest feature list** inside the app: what works on your system and what only Apple can do.
- **English and Russian**, light and dark theme, no account, no telemetry.

\* Needs the AirPods control channel: always on Linux, on Android when the phone allows it ([see below](#why-some-boxes-are-empty)), not on Windows.

## Download

Get the latest version from [Releases](https://github.com/AristarhUcolov/SyncPods/releases):

| System | File | Notes |
|---|---|---|
| Windows 10 and 11 | `SyncPods-windows-amd64.exe` (`arm64` for ARM PCs) | one file, no installer. Uses WebView2, built into Windows 11 and installed with Edge on Windows 10; without it the window opens in your browser. |
| Linux | `syncpods-<version>-linux-amd64.tar.gz` (or `arm64`) | unpack and run `./install.sh` (no root). Needs BlueZ. |
| Android 8.0 and newer | `SyncPods-<version>-android.apk` | allow installing apps from your browser or file manager. |

Or [build it yourself](docs/BUILD.md): `go run ./cmd/syncpods --demo` starts the app with simulated AirPods.

## Getting started

1. Pair the AirPods as usual in the Bluetooth settings. Pairing mode: lid open, hold the button on the back of the case (on AirPods 4, double-tap the front of the case) until the light flashes white.
2. Start SyncPods. It lives in the tray (Windows, Linux) or as a quiet notification (Android) and can start with the system.
3. Open the case nearby: the pop-up shows the battery. Put the AirPods in your ears and the music follows you.

On Android, allow *Nearby devices* and notifications when asked: they are needed to see the AirPods. If the phone stops SyncPods in the background, exclude it from battery optimization. To have messages and calls announced, turn on notification access for SyncPods; if Android greys the switch out (apps installed from an APK), first open *App info → ⋮ → Allow restricted settings*.

## What works where

The same table is in the app (*Features*), with a note for each line.

✅ Works · 🧪 Beta · 🔵 Built in · 🗓️ Planned · ➖ Not on this system · ❌ Apple only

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
| Optimized charging | ➖ | 🧪 | 🧪 |
| Battery widget | ✅ | ✅ | ✅ |

**Customization**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Rename AirPods | ➖ | ✅ | 🧪 |
| Press and hold actions | 🔵 | 🔵 | 🔵 |
| Choose press-and-hold modes | ➖ | ✅ | 🧪 |
| Press speed, hold and swipe duration | ➖ | 🧪 | 🧪 |
| Swipe volume control on/off | ➖ | 🧪 | 🧪 |
| Turn ear detection on or off | ➖ | 🧪 | 🧪 |
| Charging case sounds | ➖ | 🧪 | 🧪 |
| Tone volume | ➖ | 🧪 | 🧪 |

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
| Equalizer in the AirPods | ➖ | 🧪 | 🧪 |
| Pause when falling asleep | ➖ | 🧪 | 🧪 |

**Noise Control and Hearing**

| Feature | Windows | Linux | Android |
|---|:-:|:-:|:-:|
| Active Noise Cancellation | ➖ | ✅ | 🧪 |
| Transparency mode | ➖ | ✅ | 🧪 |
| Adaptive Audio | ➖ | ✅ | 🧪 |
| Conversation Awareness | ➖ | ✅ | 🧪 |
| Noise cancellation with one AirPod | ➖ | ✅ | 🧪 |
| Personalized Volume | ➖ | ✅ | 🧪 |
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
| Head tracking data | ➖ | 🧪 | 🧪 |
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
| Mute or hang up with a press | ➖ | 🧪 | 🧪 |
| Microphone | 🔵 | 🔵 | 🔵 |
| Choose the microphone: left, right or automatic | ➖ | 🧪 | 🧪 |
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
| Firmware version | ➖ | ✅ | 🧪 |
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

### Why some boxes are empty

- **Windows** gives apps Bluetooth Low Energy and RFCOMM, but not Bluetooth Classic L2CAP, the channel AirPods use for their settings. Everything that comes from the AirPods' broadcasts works: battery, ear detection, auto-pause, the pop-up. Settings changed once on Linux, Android or an Apple device stay stored in the AirPods. The broadcasts carry the exact battery encrypted with your AirPods' keys, which only that channel hands out: copy the key code in SyncPods on Linux or Android (*Devices → AirPods Keys*) and enter it on Windows to get exact percentages there.
- **Android** has no public API for that channel. SyncPods uses a hidden one. Without root it opens on Android 17, on Pixel phones with the March 2026 update of Android 16 and the latest Google Play system update, and on OnePlus, OPPO and realme phones with Android 16; older versions usually need root. SyncPods tries and tells you plainly; everything else works either way.
- **Hearing Aid, customized Transparency and Conversation Boost** are shared by the AirPods only with Apple devices. On Linux the computer can present itself as one: add `DeviceID = bluetooth:004C:0000:0000` to the `[General]` section of `/etc/bluetooth/main.conf` and restart Bluetooth (SyncPods shows this hint when it is needed). Other Bluetooth devices may then also see the computer as an Apple device, and AirPods may disconnect now and then in this mode; remove the line to undo. On Android it takes root hooks, which SyncPods doesn't use.
- **Apple only**: features that live in iCloud, iOS or Apple's servers (Apple Account pairing, automatic switching, Find My, Siri, Health, firmware updates, Live Translation, Apple's spatial audio) do not exist outside Apple devices. No app can bring them.

## Sound quality

SyncPods never touches the audio stream, so it adds no delay and no loss. Quality depends on the Bluetooth codec: AirPods support SBC and AAC, and an iPhone uses AAC. You can have it too:

- **Windows 11** uses AAC with AirPods automatically (Windows 10 only has SBC). For music pick the stereo output (“Headphones”), not the hands-free “Headset”, which is meant for calls.
- **Linux**: PipeWire uses AAC when built with AAC (fdk-aac) support. Choose the “High Fidelity Playback (A2DP Sink)” profile with the AAC codec.
- **Android** picks AAC for AirPods on most phones; check *Developer options → Bluetooth audio codec*.

## Privacy and security

- No account, no telemetry, no ads. SyncPods goes online only when you click a link.
- The interface is served on `127.0.0.1` only, behind a new random token at every launch: other programs and other computers can't use it.
- All of it is open source: read it, build it, check it.

## How it works

One Go core does the work: it reads the AirPods' Bluetooth broadcasts, speaks the AirPods control protocol where the system allows it, and serves the interface (HTML, CSS and JavaScript embedded in the binary). Windows shows the interface in a WebView2 window, Linux in an app window of your browser, Android in a WebView. The protocols are described in [docs/PROTOCOL.md](docs/PROTOCOL.md), building in [docs/BUILD.md](docs/BUILD.md).

## Support the project

SyncPods is free and will stay free. If it saved you from buying an app, you can support its development:

- [Ko-fi](https://ko-fi.com/AristarhUcolov)
- [Buy Me a Coffee](https://buymeacoffee.com/aristarh.ucolov)
- [DonationAlerts](https://www.donationalerts.com/c/aristarh_ucolov)

Bug reports, translations and pull requests help just as much.

## License

[GNU GPL v3.0](LICENSE): you may use, study, share and change SyncPods; versions you distribute stay free and open under the same license.

AirPods, iPhone, Siri, iCloud and Find My are trademarks of Apple Inc. SyncPods is an independent project, not affiliated with, authorized or endorsed by Apple.
