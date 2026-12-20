# How SyncPods talks to AirPods · Как SyncPods общается с AirPods

[English](#english) · [Русский](#русский)

---

## English

<sub><a href="#русский">Русский ↓</a></sub>

AirPods speak three languages besides audio. SyncPods implements them from
scratch in Go, after the public reverse-engineering work of the community
(see *Credits* at the end). Apple publishes neither, so everything here is
observed behaviour, and firmware updates can change it.

| Channel | What it carries | Needs | Where SyncPods uses it |
|---|---|---|---|
| **BLE advertisements** (Apple "proximity pairing" message) | battery of each AirPod and the case (in 10 % steps; exact with the AirPods' key), charging, in-ear, lid open, model, color | nothing: anyone nearby can read them | Windows, Linux, Android |
| **AAP**, the Apple Accessory Protocol, over Bluetooth Classic L2CAP | noise control, conversation awareness, rename, exact battery, ear detection events, firmware and serial numbers, head tracking, press and call settings, equalizer, sleep detection, charge limit, the keys | an open L2CAP channel to the connected AirPods | Linux; Android when the phone allows it; Windows with the SyncPods driver (experimental) |
| **ATT**, the Attribute Protocol, over Bluetooth Classic L2CAP | Transparency customization, Conversation Boost, hearing aid audiogram, Loud Sound Reduction | the host must present Apple's Device ID | Linux |
| **Device ID record** (SDP), read by the system | the exact model: vendor `0x004C`, product ID | a Bluetooth Classic connection | Linux (modalias); Windows (the device ID of the AirPods' AAP service: `…_VID&0001004C_PID&201B`); Android asks for it with the hidden `BluetoothDevice.sdpSearch()` and gets an `SdpDipRecord` broadcast |
| **Hands-free battery report**, which the AirPods send the phone | one level for both AirPods, in 10 % steps | a hands-free connection | Android, while no broadcasts arrive (the level Android shows in its Bluetooth settings) |

### 1. BLE advertisements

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

**Key codes.** Windows without the SyncPods driver can't open the control
channel, so it can't ask for the keys. SyncPods on Linux or Android shows them as a key code to
enter on Windows (*Devices → AirPods Keys*); spaces and letter case are
ignored. Code: `internal/core/keys.go`.

```
SPK1-<Bluetooth address, 12 hex digits>-<IRK, 32 hex digits>[-<encryption key, 32 hex digits>]
```

### 2. AAP, the Apple Accessory Protocol

The control channel is an L2CAP connection on **PSM `0x1001`** to the
connected AirPods (Bluetooth Classic, not BLE). Their SDP records list the
service UUID `74ec2172-0bad-4d01-8f77-997b2be0722a`, which is how
SyncPods recognizes AirPods with a custom name. Code: `internal/aap`.

| System | How the channel is opened |
|---|---|
| Linux | a normal `AF_BLUETOOTH` / `BTPROTO_L2CAP` `SOCK_SEQPACKET` socket, security level medium, no root (`internal/platform/linux/l2cap.go`) |
| Android | `BluetoothSocket`'s hidden constructor (its shape changed between releases), falling back to the hidden `BluetoothDevice.createL2capSocket(int)` (`AapSocket.kt`). Android 17, Pixel phones with the March 2026 update of Android 16 and OnePlus, OPPO and realme phones with Android 16 accept PSM `0x1001` without root; older stacks usually refuse it, and then only root (a patched stack) helps. SyncPods detects this and says so in the app. |
| Windows | Windows gives apps RFCOMM and BLE, but no Classic L2CAP, so the experimental SyncPods kernel driver opens the channel (`driver/windows`, see [DRIVER.md](DRIVER.md); `internal/platform/win/aapdriver.go`). Without the driver, settings changed elsewhere stay stored in the AirPods. |

#### Session start

1. Handshake, always first:
   `00 00 04 00 01 00 02 00 00 00 00 00 00 00 00 00`
2. Host features (`04 00 04 00 4D 00 FF 00 00 00 00 00 00 00`): enables
   the features an iPhone unlocks, such as conversation awareness events and
   adaptive audio.
3. Subscribe to notifications: `04 00 04 00 0F 00 FF FF FF FF`.
4. Ask for the proximity keys: `04 00 04 00 30 00 05 00`.

#### Packet format

Every packet after the handshake is:

```
04 00 04 00 | opcode (uint16, little-endian) | payload
```

| Opcode | Direction | Meaning |
|---|---|---|
| `0x0004` | ← | battery: `count`, then `count ×` [component, `01`, level %, status, `01`]; component `01` single, `02` right, `04` left, `08` case; status `01` charging, `02` discharging, `04` disconnected, `05` optimized charging (on the charger, held back). The case is `04` (level 0) while no AirPod is in it, so SyncPods keeps its last level and shows it as such |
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

#### Settings (opcode `0x0009`)

Booleans are `01` = on, `02` = off. Values are padded to four bytes.

| ID | Setting | Values |
|---|---|---|
| `0x01` | microphone | `00` automatic, `01` always right, `02` always left |
| `0x0A` | automatic ear detection | boolean |
| `0x0D` | listening mode | `01` off, `02` noise cancellation, `03` transparency, `04` adaptive |
| `0x17` | press speed | `00` default, `01` slower, `02` slowest |
| `0x18` | press-and-hold duration | `00` default, `01` shorter, `02` shortest |
| `0x1A` | modes that press-and-hold cycles through | bitmask: `01` off, `02` noise cancellation, `04` transparency, `08` adaptive. AirPods 4 (ANC) don't report it on connecting |
| `0x1B` | noise cancellation with one AirPod | boolean |
| `0x1F` | tone (chime) volume | 0 – 100 |
| `0x23` | volume swipe duration | `00` default, `01` longer, `02` longest |
| `0x24` | call controls | `00 03`: press once to mute, twice to hang up (default); `00 02`: press once to hang up, twice to mute |
| `0x25` | volume swipe | boolean |
| `0x26` | personalized volume | boolean |
| `0x28` | conversation awareness | boolean |
| `0x2C` | hearing aid | [enrolled, enabled], booleans; SyncPods sends `0x33` with it |
| `0x2E` | Adaptive Audio's noise cancellation strength | 0 (lets the most noise in) – 100 (the least); the *Less noise* end of the slider is 100 |
| `0x2F` | swipe to control amplification (hearing aid) | boolean |
| `0x31` | charging case sounds | boolean |
| `0x33` | hearing assist | boolean |
| `0x34` | allow "off" in the listening modes | boolean |
| `0x35` | sleep detection | boolean |
| `0x3B` | optimized charge limit | boolean |

The AirPods report settings with the same packet, also when a setting
changes on the AirPods themselves (a long press, another device), so the
app shows the real state.

#### Head tracking

Start:
`04 00 04 00 17 00 00 00 10 00 0F 00 08 73 42 0B 08 10 10 02 1A 05 01 40 9C 00 00`

Stop:
`04 00 04 00 17 00 00 00 10 00 0F 00 08 75 42 0B 08 10 10 02 1A 05 01 00 00 00 00`

These ask for stream 16, a sample every 40 ms (`40 9C 00 00` = 40000 µs);
AirPods 4 answer only them. Older firmware streams on the earlier request
for stream 14 (`… 10 00 10 00 08 A1 02 42 0B 08 0E …`, stopped by
`… 10 00 11 00 08 7E 10 02 42 0B 08 4E …`), which SyncPods sends when no
sample has come two seconds after asking.

Samples arrive as `0x0017` packets: `00 00 10 00`, the message length
(16-bit, little-endian), then a protobuf message whose field 1 is a sequence
number and field 7 a message whose field 3 holds the sample. In the sample,
three orientation values sit at 20, 22 and 24 and two accelerations at 28
and 30 (signed 16-bit, little-endian). The sequence number grows from one
byte to two after 127, so SyncPods follows the fields instead of fixed
offsets (`internal/aap/parse.go`). This part is experimental.

The head view calibrates on the first samples and turns the second and
third orientation values into angles: pitch = (o2 + o3) / 2 and yaw =
(o2 − o3) / 2, where 32000 is 180°.

Head gestures (nod to answer a call, shake to decline) come from the two
accelerations (side to side, up and down). SyncPods smooths them,
counts swings above ±400 that alternate direction, and needs three of them
within two seconds, with one direction clearly stronger than the other.
Values above 6000 are calibration noise and are skipped.

### 3. ATT: hearing settings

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

### 4. What no protocol can give

Some iPhone features run on Apple's servers or inside iOS, not in the
AirPods: Apple Account pairing and iCloud sync, automatic switching between
Apple devices, Find My, Siri, Health, firmware updates, Live Translation
and Apple's spatial audio renderer. The AirPods do not offer them to other
systems, so no app can. The *Features* page in SyncPods lists honestly what
works on each system.

### Credits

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

---

## Русский

<sub><a href="#english">English ↑</a></sub>

Кроме звука, AirPods говорят на трёх языках. SyncPods реализует их с нуля на
Go по открытым исследованиям сообщества (см. «Благодарности» в конце). Apple
не публикует ни один из них, поэтому всё описанное здесь — наблюдаемое
поведение, и обновления прошивки могут его изменить.

| Канал | Что передаёт | Что нужно | Где SyncPods его использует |
|---|---|---|---|
| **BLE-трансляции** (сообщение Apple «proximity pairing») | заряд каждого наушника и кейса (шагами по 10 %; точный — с ключом AirPods), зарядка, положение в ухе, открытая крышка, модель, цвет | ничего: их может прочитать любой рядом | Windows, Linux, Android |
| **AAP**, Apple Accessory Protocol, поверх Bluetooth Classic L2CAP | управление шумом, адаптация к разговору, переименование, точный заряд, события датчиков уха, прошивка и серийные номера, отслеживание головы, настройки нажатий и звонков, эквалайзер, распознавание сна, предел зарядки, ключи | открытый канал L2CAP к подключённым AirPods | Linux; Android, если телефон позволяет; Windows с драйвером SyncPods (экспериментальный) |
| **ATT**, Attribute Protocol, поверх Bluetooth Classic L2CAP | своя настройка прозрачности, усиление разговора, аудиограмма слухового аппарата, снижение громких звуков | хост должен представляться с Device ID Apple | Linux |
| **Запись Device ID** (SDP), её читает система | точная модель: производитель `0x004C`, ID продукта | подключение Bluetooth Classic | Linux (modalias); Windows (ID устройства службы AAP у AirPods: `…_VID&0001004C_PID&201B`); Android запрашивает её скрытым `BluetoothDevice.sdpSearch()` и получает широковещательное сообщение с `SdpDipRecord` |
| **Заряд по профилю hands-free**, который AirPods сообщают телефону | один уровень для обоих наушников, шагами по 10 % | подключение по hands-free | Android, пока нет трансляций (тот же уровень, что в настройках Bluetooth Android) |

### 1. BLE-трансляции

AirPods транслируют данные производителя с идентификатором компании Apple
`0x004C`. Полезная нагрузка — список сообщений Continuity (тип, длина,
данные); AirPods и Beats отправляют тип `0x07`, «proximity pairing». Код:
`internal/ble/proximity.go`.

Смещения внутри сообщения `0x07`:

| Смещение | Значение |
|---|---|
| 0 | тип, `0x07` |
| 1 | длина, обычно `0x19` |
| 2 | `0x01`, если наушники сопряжены с каким-либо устройством |
| 3–4 | идентификатор продукта, little-endian (`0x0E 0x20` → `0x200E`, AirPods Pro) |
| 5 | состояние: `0x20` — транслирующий наушник левый, `0x40` — он в кейсе, `0x04` — оба в кейсе, `0x02` — транслирующий наушник в ухе, `0x08` — другой наушник в ухе |
| 6 | заряд: младший полубайт — транслирующий наушник, старший — другой (`0`–`10` → 0–100 %, `0xF` — неизвестно) |
| 7 | младший полубайт — заряд кейса; старший — флаги зарядки (`0x1` транслирующий наушник, `0x2` другой, `0x4` кейс) |
| 8 | крышка: биты 0–2 считают открытия, сброшенный бит 3 — крышка открыта |
| 9 | цвет |
| 10 | состояние подключения |
| 11–26 | зашифрованная часть (точный заряд и другое; нужен ключ, см. ниже) |

Поскольку «транслирующий наушник» меняется, SyncPods сопоставляет значения
левого и правого по биту состояния `0x20`.

**Какие AirPods мои?** AirPods используют распознаваемый приватный адрес
(resolvable private address), который меняется каждые несколько минут. По
AAP (раздел 2) SyncPods запрашивает *Identity Resolving Key*; с ним
`ble.ResolveRPA` проверяет адрес стандартной функцией `ah()` из
спецификации Bluetooth Core (Vol 3, Part H, 2.2.2) — так ваши AirPods
отличаются от AirPods на соседнем сиденье. Без ключа (Windows без кода
ключей или до первого подключения по AAP) SyncPods сопоставляет по модели и
силе сигнала.

**Точный заряд.** Зашифрованная часть (байты 11–26) — один блок AES-128,
зашифрованный в режиме ECB *ключом шифрования* AirPods (второй ключ из
раздела 2). После расшифровки байт 1 содержит транслирующий наушник, байт 2 —
другой наушник, байт 3 — кейс: бит 7 — зарядка, биты 0–6 — заряд в процентах
(`0xFF` или больше 100 — неизвестно). Неверный ключ даёт случайные байты,
поэтому SyncPods принимает результат, только если каждый уровень отличается
от открытого значения не больше чем на 10 пунктов и хотя бы один уровень
можно сравнить. Код: `internal/ble/decrypt.go`.

**Коды ключей.** Windows без драйвера SyncPods не может открыть канал
управления, поэтому не может запросить ключи. SyncPods на Linux или Android показывает их в виде кода
ключей, который нужно ввести на Windows (*Устройства → Ключи AirPods*);
пробелы и регистр букв не важны. Код: `internal/core/keys.go`.

```
SPK1-<Bluetooth-адрес, 12 hex-цифр>-<IRK, 32 hex-цифры>[-<ключ шифрования, 32 hex-цифры>]
```

### 2. AAP — Apple Accessory Protocol

Канал управления — соединение L2CAP на **PSM `0x1001`** с подключёнными
AirPods (Bluetooth Classic, не BLE). В их записях SDP есть UUID сервиса
`74ec2172-0bad-4d01-8f77-997b2be0722a` — по нему SyncPods узнаёт AirPods,
которым дали своё имя. Код: `internal/aap`.

| Система | Как открывается канал |
|---|---|
| Linux | обычный сокет `AF_BLUETOOTH` / `BTPROTO_L2CAP` `SOCK_SEQPACKET`, уровень безопасности medium, без root (`internal/platform/linux/l2cap.go`) |
| Android | скрытый конструктор `BluetoothSocket` (его сигнатура менялась между версиями), а если не вышло — скрытый `BluetoothDevice.createL2capSocket(int)` (`AapSocket.kt`). Android 17, Pixel с мартовским обновлением Android 16 (2026) и OnePlus, OPPO и realme с Android 16 принимают PSM `0x1001` без root; более старые стеки обычно отказывают, и тогда помогает только root (пропатченный стек). SyncPods это определяет и сообщает в приложении. |
| Windows | Windows даёт приложениям RFCOMM и BLE, но не Classic L2CAP, поэтому канал открывает экспериментальный драйвер ядра SyncPods (`driver/windows`, см. [DRIVER.md](DRIVER.md); `internal/platform/win/aapdriver.go`). Без драйвера настройки, изменённые в другом месте, остаются в AirPods. |

#### Начало сеанса

1. Рукопожатие, всегда первым:
   `00 00 04 00 01 00 02 00 00 00 00 00 00 00 00 00`
2. Возможности хоста (`04 00 04 00 4D 00 FF 00 00 00 00 00 00 00`): включают
   функции, которые открывает iPhone, например события адаптации к разговору
   и адаптивный звук.
3. Подписка на уведомления: `04 00 04 00 0F 00 FF FF FF FF`.
4. Запрос ключей близости: `04 00 04 00 30 00 05 00`.

#### Формат пакетов

Каждый пакет после рукопожатия выглядит так:

```
04 00 04 00 | код операции (uint16, little-endian) | данные
```

| Код | Направление | Значение |
|---|---|---|
| `0x0004` | ← | заряд: `count`, затем `count ×` [компонент, `01`, заряд %, состояние, `01`]; компонент `01` единственный, `02` правый, `04` левый, `08` кейс; состояние `01` заряжается, `02` разряжается, `04` отключён, `05` оптимизированная зарядка (на зарядке, но заряд придержан). Кейс приходит как `04` (заряд 0), пока в нём нет ни одного наушника, поэтому SyncPods хранит его последний заряд и показывает его с пометкой |
| `0x0006` | ← | датчики уха: [основной наушник, второй наушник], каждый `00` в ухе, `01` не в ухе, `02` в кейсе |
| `0x0009` | ↔ | настройка (см. ниже): [id, v0, v1, v2, v3] |
| `0x000F` | → | подписка на уведомления |
| `0x0017` | ↔ | отслеживание головы: запросы старта и остановки и отсчёты ориентации |
| `0x0019` | ← | нажатие на ножку (когда нажатия обрабатывает хост): [тип, наушник]; тип `05` одиночное, `06` двойное, `07` тройное, `08` долгое; наушник `01` левый, `02` правый |
| `0x001A` | → | переименование: [`01`, длина, `00`, имя в UTF-8], не больше 32 байт |
| `0x001D` | ← | сведения об устройстве: строки, разделённые NUL (имя, номер модели, производитель, серийные номера, версии прошивки). Номер модели (`A2084`, …) называет модель, если трансляция этого ещё не сделала. |
| `0x0030` / `0x0031` | → / ← | запрос / ответ ключей близости: `count`, затем `count ×` [тип, `00`, длина, `00`, ключ]; тип `01` IRK, `04` ключ шифрования |
| `0x004B` | ← | адаптация к разговору: последний байт — уровень речи (1–2 вы начали говорить, 3+ перестали, 8–9 возврат к обычному) |
| `0x004D` | → | возможности хоста |
| `0x0063` | ↔ | эквалайзер (свежая прошивка): [`05 00 01`, состояние, низкие, средние, высокие]; состояние `02` своя настройка, `01` собственная настройка AirPods; полосы 0–100, 50 — без изменений |

#### Настройки (код `0x0009`)

Логические значения: `01` — вкл., `02` — выкл. Значения дополняются до
четырёх байт.

| ID | Настройка | Значения |
|---|---|---|
| `0x01` | микрофон | `00` автоматически, `01` всегда правый, `02` всегда левый |
| `0x0A` | автоматическое определение уха | логическое |
| `0x0D` | режим прослушивания | `01` выкл., `02` шумоподавление, `03` прозрачность, `04` адаптивный |
| `0x17` | скорость нажатия | `00` по умолчанию, `01` медленнее, `02` ещё медленнее |
| `0x18` | длительность нажатия и удержания | `00` по умолчанию, `01` короче, `02` ещё короче |
| `0x1A` | режимы, между которыми переключает удержание | битовая маска: `01` выкл., `02` шумоподавление, `04` прозрачность, `08` адаптивный. AirPods 4 (ANC) не сообщают его при подключении |
| `0x1B` | шумоподавление с одним наушником | логическое |
| `0x1F` | громкость сигналов | 0 – 100 |
| `0x23` | длительность свайпа громкости | `00` по умолчанию, `01` дольше, `02` ещё дольше |
| `0x24` | управление звонками | `00 03`: одно нажатие выключает микрофон, два — завершают звонок (по умолчанию); `00 02`: одно нажатие завершает звонок, два — выключают микрофон |
| `0x25` | свайп громкости | логическое |
| `0x26` | персонализированная громкость | логическое |
| `0x28` | адаптация к разговору | логическое |
| `0x2C` | слуховой аппарат | [настроен, включён], логические; вместе с ним SyncPods отправляет `0x33` |
| `0x2E` | сила шумоподавления адаптивного звука | 0 (пропускает больше всего шума) – 100 (меньше всего); край ползунка «Меньше шума» — 100 |
| `0x2F` | свайп для управления усилением (слуховой аппарат) | логическое |
| `0x31` | звуки зарядного кейса | логическое |
| `0x33` | помощь слуху | логическое |
| `0x34` | разрешить «выкл.» среди режимов прослушивания | логическое |
| `0x35` | распознавание сна | логическое |
| `0x3B` | оптимизированный предел зарядки | логическое |

AirPods сообщают настройки тем же пакетом, в том числе когда настройка
меняется на самих AirPods (долгое нажатие, другое устройство), поэтому
приложение показывает настоящее состояние.

#### Отслеживание головы

Старт:
`04 00 04 00 17 00 00 00 10 00 0F 00 08 73 42 0B 08 10 10 02 1A 05 01 40 9C 00 00`

Стоп:
`04 00 04 00 17 00 00 00 10 00 0F 00 08 75 42 0B 08 10 10 02 1A 05 01 00 00 00 00`

Они запрашивают поток 16, отсчёт каждые 40 мс (`40 9C 00 00` = 40000 мкс);
AirPods 4 отвечают только на них. Старые прошивки передают данные по
прежнему запросу потока 14 (`… 10 00 10 00 08 A1 02 42 0B 08 0E …`,
остановка — `… 10 00 11 00 08 7E 10 02 42 0B 08 4E …`); SyncPods отправляет
его, если через две секунды после запроса не пришло ни одного отсчёта.

Отсчёты приходят пакетами `0x0017`: `00 00 10 00`, длина сообщения
(16 бит, little-endian), затем сообщение protobuf, где поле 1 — номер
отсчёта, а поле 7 — сообщение, в поле 3 которого лежит сам отсчёт. В отсчёте
три значения ориентации — по смещениям 20, 22 и 24, два ускорения — по 28 и
30 (знаковые 16-битные, little-endian). После 127 номер отсчёта занимает уже
не один байт, а два, поэтому SyncPods идёт по полям, а не по фиксированным
смещениям (`internal/aap/parse.go`). Эта часть экспериментальная.

Вид головы калибруется по первым отсчётам и превращает второе и третье
значения ориентации в углы: наклон (pitch) = (o2 + o3) / 2 и поворот (yaw) =
(o2 − o3) / 2, где 32000 — это 180°.

Жесты головой (кивнуть, чтобы ответить на звонок, покачать головой, чтобы
отклонить) берутся из двух ускорений (из стороны в сторону и вверх-вниз). SyncPods сглаживает их, считает качания сильнее ±400 с
чередованием направления и требует трёх таких качаний за две секунды, причём
одно направление должно быть явно сильнее другого. Значения больше 6000 —
шум калибровки, они пропускаются.

### 3. ATT: настройки слуха

Некоторые настройки хранятся в атрибутах, которые AirPods отдают по Attribute
Protocol (протокол, на котором работает BLE GATT), здесь — по каналу
Bluetooth Classic L2CAP на **PSM `0x001F`**. AirPods отвечают только хостам,
которые представляются с Device ID Apple (производитель `0x004C`); на Linux
это строка `DeviceID = bluetooth:004C:0000:0000` в `/etc/bluetooth/main.conf`,
которую SyncPods определяет по modalias адаптера. Код: `internal/att`,
`internal/core/att.go`.

Дескрипторы (handles) — 16-битные, little-endian. SyncPods использует чтение
(`0A handle` → `0B value`), запись (`12 handle value` → `13`), уведомления
(`1B handle value`) и индикации (`1D`, подтверждаются `1E`); ошибки приходят
как `01 request handle code`. Чтобы подписаться, SyncPods пишет `01` в
дескриптор, следующий за значением (его конфигурацию клиента). Запросы от
AirPods отклоняются: поиск — с «attribute not found» (`0x0A`), остальное — с
«request not supported» (`0x06`).

| Дескриптор | Значение |
|---|---|
| `0x0018` | своя настройка прозрачности (100 или 104 байта) |
| `0x001B` | снижение громких звуков: `01` вкл., `00` выкл. (уведомлений не шлёт) |
| `0x002A` | слуховой аппарат (104 байта или больше) |

Оба больших значения — 32-битные числа с плавающей точкой (little-endian) в
одной раскладке: 4-байтовый заголовок, левое ухо со смещения 4, правое — со
смещения 52 и, на новой прошивке, усиление собственного голоса со
смещения 100. Каждое ухо — двенадцать чисел: восемь полос эквалайзера,
усиление (−1 … 1), тон (−1 темнее … 1 ярче), усиление разговора (1 или 0) и
подавление окружающего шума (0 … 1).

- В прозрачности заголовок — число, 1 = своя настройка включена.
- В слуховом аппарате заголовок равен `02 02 60 00` (SyncPods, как и iPhone,
  пишет `64` в его третий байт), а восемь полос эквалайзера — это
  аудиограмма: потеря слуха в дБ HL на частотах 250, 500, 1000, 2000, 3000,
  4000, 6000 и 8000 Гц. Байты, которые SyncPods не знает, записываются
  обратно такими, какими были прочитаны.

Приложение показывает одно усиление и баланс левый/правый: левое = усиление −
баланс / 2, правое = усиление + баланс / 2, поэтому при обратном чтении
получаются те же два значения.

### 4. Чего не даёт ни один протокол

Некоторые функции iPhone работают на серверах Apple или внутри iOS, а не в
AirPods: привязка к Apple Account и синхронизация iCloud, автопереключение
между устройствами Apple, «Локатор», Siri, «Здоровье», обновление прошивки,
живой перевод и движок пространственного аудио Apple. AirPods не предлагают
их другим системам, поэтому их не может дать ни одно приложение. Раздел
«Возможности» в SyncPods честно показывает, что работает в каждой системе.

### Благодарности

Знания о протоколах получены от людей, которые опубликовали свои
исследования:

- [LibrePods](https://github.com/kavishdevar/librepods) (прежде
  «AirPods Like Normal», автор — Kavish Devar): пакеты AAP, атрибуты слуха,
  зашифрованный заряд и подход к сокетам на Android;
- [OpenPods](https://github.com/adolfintel/OpenPods) и
  [AirPodsDesktop](https://github.com/SpriteOvO/AirPodsDesktop): формат
  BLE-трансляций;
- [furiousMAC/continuity](https://github.com/furiousMAC/continuity): типы
  сообщений Apple Continuity.

SyncPods не использует код этих проектов: это независимая реализация на Go.
