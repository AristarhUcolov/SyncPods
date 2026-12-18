# How SyncPods talks to AirPods

AirPods speak three languages besides audio. SyncPods implements them from
scratch in Go, after the public reverse-engineering work of the community
(see *Credits* at the end). Apple publishes neither, so everything here is
observed behaviour, and firmware updates can change it.

| Channel | What it carries | Needs | Where SyncPods uses it |
|---|---|---|---|
| **BLE advertisements** (Apple "proximity pairing" message) | battery of each AirPod and the case (in 10 % steps; exact with the AirPods' key), charging, in-ear, lid open, model, color | nothing: anyone nearby can read them | Windows, Linux, Android |
| **AAP**, the Apple Accessory Protocol, over Bluetooth Classic L2CAP | noise control, conversation awareness, rename, exact battery, ear detection events, firmware and serial numbers, head tracking, press and call settings, equalizer, sleep detection, charge limit, the keys | an open L2CAP channel to the connected AirPods | Linux; Android when the phone allows it |
| **ATT**, the Attribute Protocol, over Bluetooth Classic L2CAP | Transparency customization, Conversation Boost, hearing aid audiogram, Loud Sound Reduction | the host must present Apple's Device ID | Linux |

## 1. BLE advertisements

AirPods advertise manufacturer-specific data with Apple's company ID
`0x004C`. The payload is a list of Continuity messages (type, length,
data); AirPods and Beats send type `0x07`, "proximity pairing". Code:
`internal/ble/proximity.go`.

Offsets inside the `0x07` message:

| Offset | Meaning |
|---|---|
| 0 | type, `0x07` |
| 1 | length, usually `0x19` |
| 2 | `0x01` when paired to some device |
| 3–4 | product ID, little-endian (`0x0E 0x20` → `0x200E`, AirPods Pro) |
| 5 | status: `0x20` the broadcasting pod is the left one, `0x40` it is in the case, `0x04` both are in the case, `0x02` the broadcasting pod is in an ear, `0x08` the other pod is in an ear |
| 6 | battery: low nibble = broadcasting pod, high nibble = the other pod (`0`–`10` → 0–100 %, `0xF` unknown) |
| 7 | low nibble = case battery; high nibble = charging flags (`0x1` broadcasting pod, `0x2` other pod, `0x4` case) |
| 8 | lid: bits 0–2 count lid openings, bit 3 clear = lid open |
| 9 | color |
| 10 | connection state |
| 11–26 | encrypted part (exact battery and more; needs the key below) |

Because the "broadcasting pod" changes, SyncPods maps the left/right values
with the status bit `0x20`.

**Which AirPods are mine?** AirPods use a resolvable private address that
changes every few minutes. Over AAP (section 2) SyncPods asks for the
*Identity Resolving Key*; with it, `ble.ResolveRPA` checks an address with
the standard `ah()` function of the Bluetooth Core specification (Vol 3,
Part H, 2.2.2), which tells your AirPods from the ones on the next seat.
Without the key (Windows without a key code, or before the first AAP
connection) SyncPods matches by model and signal strength.

**Exact battery.** The encrypted part (bytes 11–26) is one AES-128 block,
encrypted in ECB mode with the AirPods' *encryption key* (the second key
of section 2). Decrypted, byte 1 holds the broadcasting pod, byte 2 the
other pod and byte 3 the case: bit 7 = charging, bits 0–6 = battery in
percent (`0xFF` or more than 100: unknown). A wrong key gives random
bytes, so SyncPods accepts the result only when every level is within
10 points of the clear value and at least one level can be compared.
Code: `internal/ble/decrypt.go`.

**Key codes.** Windows can't open the control channel, so it can't ask
for the keys. SyncPods on Linux or Android shows them as a key code to
enter on Windows (*Devices → AirPods Keys*); spaces and letter case are
ignored. Code: `internal/core/keys.go`.

```
SPK1-<Bluetooth address, 12 hex digits>-<IRK, 32 hex digits>[-<encryption key, 32 hex digits>]
```

## 2. AAP, the Apple Accessory Protocol

The control channel is an L2CAP connection on **PSM `0x1001`** to the
connected AirPods (Bluetooth Classic, not BLE). Their SDP records list the
service UUID `74ec2172-0bad-4d01-8f77-997b2be0722a`, which is how
SyncPods recognizes AirPods with a custom name. Code: `internal/aap`.

| System | How the channel is opened |
|---|---|
| Linux | a normal `AF_BLUETOOTH` / `BTPROTO_L2CAP` `SOCK_SEQPACKET` socket, security level medium, no root (`internal/platform/linux/l2cap.go`) |
| Android | `BluetoothSocket`'s hidden constructor (its shape changed between releases), falling back to the hidden `BluetoothDevice.createL2capSocket(int)` (`AapSocket.kt`). Android 17, Pixel phones with the March 2026 update of Android 16 and OnePlus, OPPO and realme phones with Android 16 accept PSM `0x1001` without root; older stacks usually refuse it, and then only root (a patched stack) helps. SyncPods detects this and says so in the app. |
| Windows | not possible: Windows gives apps RFCOMM and BLE, but no Classic L2CAP. It would take a kernel driver. Settings changed elsewhere stay stored in the AirPods. |

### Session start

1. Handshake, always first:
   `00 00 04 00 01 00 02 00 00 00 00 00 00 00 00 00`
2. Host features (`04 00 04 00 4D 00 FF 00 00 00 00 00 00 00`): enables
   the features an iPhone unlocks, such as conversation awareness events and
   adaptive audio.
3. Subscribe to notifications: `04 00 04 00 0F 00 FF FF FF FF`.
4. Ask for the proximity keys: `04 00 04 00 30 00 05 00`.

### Packet format

Every packet after the handshake is:

```
04 00 04 00 | opcode (uint16, little-endian) | payload
```

| Opcode | Direction | Meaning |
|---|---|---|
| `0x0004` | ← | battery: `count`, then `count ×` [component, `01`, level %, status, `01`]; component `01` single, `02` right, `04` left, `08` case; status `01` charging, `02` discharging, `04` disconnected, `05` optimized charging (on the charger, held back) |
| `0x0006` | ← | ear detection: [primary pod, secondary pod], each `00` in ear, `01` out of ear, `02` in the case |
| `0x0009` | ↔ | a setting (see below): [id, v0, v1, v2, v3] |
| `0x000F` | → | notification subscription |
| `0x0017` | ↔ | head tracking: start/stop requests and orientation samples |
| `0x0019` | ← | stem press (when the host handles presses): [type, pod]; type `05` single, `06` double, `07` triple, `08` long; pod `01` left, `02` right |
| `0x001A` | → | rename: [`01`, length, `00`, UTF-8 name], at most 32 bytes |
| `0x001D` | ← | device information: NUL-separated strings (name, model number, manufacturer, serial numbers, firmware versions). The model number (`A2084`, …) names the model when the broadcast hasn't. |
| `0x0030` / `0x0031` | → / ← | proximity keys request / response: `count`, then `count ×` [type, `00`, length, `00`, key]; type `01` IRK, `04` encryption key |
| `0x004B` | ← | conversation awareness: the last byte is the speech level (1–2 you started speaking, 3+ you stopped, 8–9 back to normal) |
| `0x004D` | → | host features |
| `0x0063` | ↔ | equalizer (recent firmware): [`05 00 01`, state, bass, mids, treble]; state `02` custom, `01` the AirPods' own tuning; bands 0–100, 50 is flat |

### Settings (opcode `0x0009`)

Booleans are `01` = on, `02` = off. Values are padded to four bytes.

| ID | Setting | Values |
|---|---|---|
| `0x01` | microphone | `00` automatic, `01` always right, `02` always left |
| `0x0A` | automatic ear detection | boolean |
| `0x0D` | listening mode | `01` off, `02` noise cancellation, `03` transparency, `04` adaptive |
| `0x17` | press speed | `00` default, `01` slower, `02` slowest |
| `0x18` | press-and-hold duration | `00` default, `01` shorter, `02` shortest |
| `0x1A` | modes that press-and-hold cycles through | bitmask: `01` off, `02` noise cancellation, `04` transparency, `08` adaptive |
| `0x1B` | noise cancellation with one AirPod | boolean |
| `0x1F` | tone (chime) volume | 0 – 100 |
| `0x23` | volume swipe duration | `00` default, `01` longer, `02` longest |
| `0x24` | call controls | `00 03`: press once to mute, twice to hang up (default); `00 02`: press once to hang up, twice to mute |
| `0x25` | volume swipe | boolean |
| `0x26` | personalized volume | boolean |
| `0x28` | conversation awareness | boolean |
| `0x2C` | hearing aid | [enrolled, enabled], booleans; SyncPods sends `0x33` with it |
| `0x2E` | adaptive audio strength | 0 (less noise) – 100 (more) |
| `0x2F` | swipe to control amplification (hearing aid) | boolean |
| `0x31` | charging case sounds | boolean |
| `0x33` | hearing assist | boolean |
| `0x34` | allow "off" in the listening modes | boolean |
| `0x35` | sleep detection | boolean |
| `0x3B` | optimized charge limit | boolean |

The AirPods report settings with the same packet, also when a setting
changes on the AirPods themselves (a long press, another device), so the
app shows the real state.

### Head tracking

Start:
`04 00 04 00 17 00 00 00 10 00 10 00 08 A1 02 42 0B 08 0E 10 02 1A 05 01 40 9C 00 00`

Stop:
`04 00 04 00 17 00 00 00 10 00 11 00 08 7E 10 02 42 0B 08 4E 10 02 1A 05 01 00 00 00 00`

Samples arrive as `0x0017` packets; SyncPods reads three orientation values
at offsets 43, 45 and 47 and two accelerations at 51 and 53 (signed 16-bit,
little-endian). This part is experimental.

The head view calibrates on the first samples and turns the second and
third orientation values into angles: pitch = (o2 + o3) / 2 and yaw =
(o2 − o3) / 2, where 32000 is 180°.

Head gestures (nod to answer a call, shake to decline) come from the values
at offsets 51 (side to side) and 53 (up and down). SyncPods smooths them,
counts swings above ±400 that alternate direction, and needs three of them
within two seconds, with one direction clearly stronger than the other.
Values above 6000 are calibration noise and are skipped.

## 3. ATT: hearing settings

Some settings live in attributes that the AirPods serve with the Attribute
Protocol (the protocol behind BLE GATT), here over a Bluetooth Classic
L2CAP channel on **PSM `0x001F`**. The AirPods answer only hosts that
present Apple's Device ID (vendor `0x004C`); on Linux that is the line
`DeviceID = bluetooth:004C:0000:0000` in `/etc/bluetooth/main.conf`, which
SyncPods detects from the adapter's modalias. Code: `internal/att`,
`internal/core/att.go`.

Handles are 16-bit little-endian. SyncPods uses Read (`0A handle` →
`0B value`), Write (`12 handle value` → `13`), notifications (`1B handle
value`) and indications (`1D`, confirmed with `1E`); failures come as
`01 request handle code`. To subscribe it writes `01` to the handle after
the value (its client configuration). Requests from the AirPods are
refused: discovery with "attribute not found" (`0x0A`), the rest with
"request not supported" (`0x06`).

| Handle | Value |
|---|---|
| `0x0018` | Transparency customization (100 or 104 bytes) |
| `0x001B` | Loud Sound Reduction: `01` on, `00` off (sends no notifications) |
| `0x002A` | hearing aid (104 bytes or more) |

Both large values are little-endian 32-bit floats in one layout: a
4-byte head, the left ear at offset 4, the right ear at 52 and, on newer
firmware, own-voice amplification at 100. Each ear is twelve floats:
eight EQ bands, amplification (−1 … 1), tone (−1 darker … 1 brighter),
Conversation Boost (1 or 0) and ambient noise reduction (0 … 1).

- In Transparency the head is a float, 1 = customization on.
- In the hearing aid the head reads `02 02 60 00` (SyncPods, like the
  iPhone, writes `64` in its third byte), and the eight EQ bands are the
  audiogram: hearing loss in dB HL at 250, 500, 1000, 2000, 3000, 4000,
  6000 and 8000 Hz. Bytes SyncPods doesn't know are written back as read.

The app shows one amplification and a left/right balance: left =
amplification − balance / 2, right = amplification + balance / 2, so
reading back gives the same two values.

## 4. What no protocol can give

Some iPhone features run on Apple's servers or inside iOS, not in the
AirPods: Apple Account pairing and iCloud sync, automatic switching between
Apple devices, Find My, Siri, Health, firmware updates, Live Translation
and Apple's spatial audio renderer. The AirPods do not offer them to other
systems, so no app can. The *Features* page in SyncPods lists honestly what
works on each system.

## Credits

The protocol knowledge comes from people who published their research:

- [LibrePods](https://github.com/kavishdevar/librepods) (formerly
  "AirPods Like Normal") by Kavish Devar: the AAP packets, the hearing
  attributes, the encrypted battery and the Android socket approach;
- [OpenPods](https://github.com/adolfintel/OpenPods) and
  [AirPodsDesktop](https://github.com/SpriteOvO/AirPodsDesktop): the
  BLE advertisement format;
- [furiousMAC/continuity](https://github.com/furiousMAC/continuity): Apple
  Continuity message types.

SyncPods shares no code with these projects; it is an independent
implementation in Go.
