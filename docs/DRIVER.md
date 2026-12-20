# The SyncPods driver for Windows · Драйвер SyncPods для Windows

[English](#english) · [Русский](#русский)

---

## English

<sub><a href="#русский">Русский ↓</a></sub>

Noise control, conversation awareness, renaming, exact battery and the other
AirPods settings travel over one Bluetooth Classic channel: AAP, on L2CAP
PSM `0x1001` (see [PROTOCOL.md](PROTOCOL.md)). Windows does not let apps open
L2CAP channels, only the kernel can. The SyncPods driver is a small open-source
kernel driver that opens this one channel for SyncPods. Everything else stays
in the app: the protocol code is the same as on Linux.

> **Status: in testing.** Tested with AirPods 4 (ANC) on Windows 11 (x64,
> with Memory integrity on): noise control, Adaptive Audio, conversation
> awareness, exact battery, head tracking and the other settings work. Test
> builds are signed only with a certificate made on your own PC, so Windows
> loads them only in *test mode*. Without the driver SyncPods works as
> before: battery, ear detection, auto-pause and the pop-up come from the
> AirPods' broadcasts.

### How it works

1. When AirPods or Beats are paired, Windows reads their service list and
   makes a device for each service. One of them is the AAP service
   (`BTHENUM\{74ec2172-0bad-4d01-8f77-997b2be0722a}`), which Windows leaves
   without a driver. The SyncPods driver installs on it, one device per pair
   of AirPods, shown in Device Manager under *Bluetooth* as
   *SyncPods AirPods control channel*.
2. While the AirPods are connected, SyncPods opens the driver's device; the
   driver opens the AAP channel to those AirPods and passes packets in both
   directions. Closing the device closes the channel.
3. SyncPods notices when the driver is installed or removed and opens or
   closes the channel by itself, without reconnecting the AirPods.

### Security and privacy

- The driver opens only PSM `0x1001`, and only to the AirPods whose device it
  is installed on: Windows tells the driver the address, the app cannot choose
  another device or channel.
- Only the system, administrators and users signed in to the PC can open
  it.
- It stores nothing, writes no logs and has no network code.
- The code is short and open: [`driver/windows/SyncPodsAAP.c`](../driver/windows/SyncPodsAAP.c),
  built with all warnings treated as errors.
- The test install script deletes the private key of its certificate right
  after signing, so nothing else can ever be signed with the certificate your
  PC trusts.

### Install a test build

You need administrator rights and about ten minutes.

1. **Download** the `windows-driver` artifact from the latest successful run
   of the *Build* workflow on the project's
   [Actions page](https://github.com/AristarhUcolov/SyncPods/actions) (it
   needs a GitHub account) and unpack it. It has the driver for `x64` and
   `arm64`, the scripts and this guide.
2. **BitLocker.** If your system drive is encrypted (BitLocker or *Device
   encryption*), changing Secure Boot can make Windows ask for the recovery
   key at the next start. Save the key first: in an administrator terminal,
   `manage-bde -protectors -get C:` shows it, or find it at
   [account.microsoft.com/devices/recoverykey](https://account.microsoft.com/devices/recoverykey).
   Then pause BitLocker for the next three restarts:
   `manage-bde -protectors -disable C: -RebootCount 3`.
3. **Turn Secure Boot off.** *Settings → System → Recovery → Advanced
   startup → Restart now → Troubleshoot → Advanced options → UEFI Firmware
   Settings*, then find *Secure Boot* (often under *Boot* or *Security*) and
   disable it. `Confirm-SecureBootUEFI` in an administrator PowerShell then
   answers `False`.
4. **Turn test mode on.** In an administrator terminal run
   `bcdedit /set testsigning on` and restart. *Test Mode* now shows in the
   corner of the desktop. If bcdedit says the value is protected by Secure
   Boot policy, Secure Boot is still on.
5. **Install.** Open an administrator PowerShell in the unpacked folder and run

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\install-test.ps1
   ```

   The script signs the driver with a new test certificate, trusts that
   certificate on this PC only and installs the driver.
6. Connect the AirPods and open SyncPods. The noise control and the other
   settings appear in a few seconds.

If SyncPods says that Windows refused the driver's signature, test mode is
off or Secure Boot is still on. Any other problem shows in Device Manager,
on the *SyncPods AirPods control channel* device. Other apps that bring their
own driver for the same service (MagicPods, for example) compete with it:
only one driver can serve the AirPods at a time, so remove the other one, or
pick the driver in Device Manager (*Update driver → Browse my computer →
Let me pick*).

### Remove it and leave test mode

1. In an administrator PowerShell, in the same folder:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\uninstall-test.ps1
   ```

   It removes the driver and the test certificate.
2. If BitLocker is on, pause it again:
   `manage-bde -protectors -disable C: -RebootCount 3`.
3. Run `bcdedit /set testsigning off` as administrator and restart.
4. Turn Secure Boot back on in the UEFI settings.

### A signed release

To install without test mode, Windows needs Microsoft's signature on the
driver. Microsoft signs drivers for Windows 10 and 11 through its hardware
dashboard (*attestation signing*). That takes a paid extended validation
(EV) code signing certificate and a Windows Hardware Developer account. This
is the plan for a release; until then the driver is for testers.

### Interface

[`driver/windows/public.h`](../driver/windows/public.h) is the whole
interface; [`internal/platform/win/aapdriver.go`](../internal/platform/win/aapdriver.go)
is the client in SyncPods.

- Each pair of AirPods gets a device interface of class
  `{a0d34640-e062-4c8a-9290-c0a98d456e8e}`.
- `IOCTL_SYNCPODS_AAP_GET_INFO` returns the interface version, the AirPods'
  address, the PSM and, on an open channel, the MTUs.
- Opening `<interface path>\aap` opens the channel. Every read returns one
  packet (the buffer must hold the incoming MTU), every write sends one
  packet (up to the outgoing MTU); a read and a write may run at the same
  time on an overlapped handle. Closing the handle closes the channel. Once
  the AirPods close it, reads and writes fail (`ERROR_BROKEN_PIPE`).

### Build it yourself

CI builds the driver on every run (job *Windows driver* in
[`.github/workflows/build.yml`](../.github/workflows/build.yml)). To build
locally install Visual Studio 2022 with *Desktop development with C++*, the
Windows SDK and the Windows Driver Kit (WDK) of the same version, then in a
*Developer PowerShell*:

```powershell
msbuild driver\windows\SyncPodsAAP.vcxproj /p:Configuration=Release /p:Platform=x64
```

The driver package (`SyncPodsAAP.inf`, `.sys`, `.cat`) ends up in
`driver\windows\build\x64\Release\SyncPodsAAP\`. Use `/p:Platform=ARM64` for
ARM PCs.

---

## Русский

<sub><a href="#english">English ↑</a></sub>

Управление шумом, адаптация к разговору, переименование, точный заряд и
остальные настройки AirPods идут по одному каналу Bluetooth Classic: AAP, на
L2CAP PSM `0x1001` (см. [PROTOCOL.md](PROTOCOL.md)). Windows не даёт
приложениям открывать каналы L2CAP — это может только ядро. Драйвер SyncPods —
небольшой драйвер ядра с открытым кодом, который открывает для SyncPods этот
единственный канал. Всё остальное делает приложение: код протокола тот же,
что на Linux.

> **Статус: проходит проверку.** Проверен с AirPods 4 (ANC) на Windows 11
> (x64, с включённой «Целостностью памяти»): работают управление шумом,
> адаптивный звук, адаптация к разговору, точный заряд, отслеживание головы и
> остальные настройки. Тестовые сборки подписаны только сертификатом,
> созданным на вашем же компьютере, поэтому Windows загружает их только в
> *тестовом режиме*. Без драйвера SyncPods работает как прежде: заряд,
> датчики уха, автопауза и окно при открытии кейса приходят из трансляций
> AirPods.

### Как это работает

1. Когда AirPods или Beats сопряжены, Windows читает список их служб и
   создаёт по устройству на каждую службу. Одна из них — служба AAP
   (`BTHENUM\{74ec2172-0bad-4d01-8f77-997b2be0722a}`), которую Windows
   оставляет без драйвера. Драйвер SyncPods устанавливается на неё — по
   устройству на каждую пару AirPods, в диспетчере устройств в разделе
   *Bluetooth* под именем *SyncPods AirPods control channel*.
2. Пока AirPods подключены, SyncPods открывает устройство драйвера; драйвер
   открывает канал AAP к этим AirPods и передаёт пакеты в обе стороны.
   Закрытие устройства закрывает канал.
3. SyncPods замечает установку и удаление драйвера и сам открывает или
   закрывает канал, без переподключения AirPods.

### Безопасность и приватность

- Драйвер открывает только PSM `0x1001` и только к тем AirPods, на чьё
  устройство он установлен: адрес драйверу сообщает Windows, приложение не
  может выбрать другое устройство или канал.
- Открыть его могут только система, администраторы и пользователи, которые
  вошли в этот компьютер.
- Он ничего не хранит, не ведёт журналов и не работает с сетью.
- Код короткий и открытый: [`driver/windows/SyncPodsAAP.c`](../driver/windows/SyncPodsAAP.c),
  собирается с предупреждениями как ошибками.
- Скрипт тестовой установки удаляет закрытый ключ своего сертификата сразу
  после подписи, поэтому сертификатом, которому доверяет ваш компьютер,
  больше ничего никогда не подписать.

### Установить тестовую сборку

Понадобятся права администратора и минут десять.

1. **Скачайте** артефакт `windows-driver` из последнего успешного запуска
   процесса *Build* на [странице Actions](https://github.com/AristarhUcolov/SyncPods/actions)
   проекта (нужна учётная запись GitHub) и распакуйте его. В нём драйвер для
   `x64` и `arm64`, скрипты и это руководство.
2. **BitLocker.** Если системный диск зашифрован (BitLocker или
   *Шифрование устройства*), после изменения Secure Boot Windows может
   запросить ключ восстановления при следующем запуске. Сначала сохраните
   ключ: в терминале администратора его покажет
   `manage-bde -protectors -get C:`, либо найдите его на
   [account.microsoft.com/devices/recoverykey](https://account.microsoft.com/devices/recoverykey).
   Затем приостановите BitLocker на три следующих перезапуска:
   `manage-bde -protectors -disable C: -RebootCount 3`.
3. **Отключите Secure Boot.** *Параметры → Система → Восстановление →
   Расширенные параметры запуска → Перезагрузить сейчас → Поиск и устранение
   неисправностей → Дополнительные параметры → Параметры встроенного ПО UEFI*,
   затем найдите *Secure Boot* (обычно в разделе *Boot* или *Security*) и
   отключите. После этого `Confirm-SecureBootUEFI` в PowerShell
   администратора отвечает `False`.
4. **Включите тестовый режим.** В терминале администратора выполните
   `bcdedit /set testsigning on` и перезагрузитесь. В углу рабочего стола
   появится надпись *Тестовый режим*. Если bcdedit пишет, что значение
   защищено политикой безопасной загрузки, Secure Boot ещё включён.
5. **Установите.** Откройте PowerShell администратора в распакованной папке
   и выполните

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\install-test.ps1
   ```

   Скрипт подпишет драйвер новым тестовым сертификатом, добавит этот
   сертификат в доверенные только на этом компьютере и установит драйвер.
6. Подключите AirPods и откройте SyncPods. Управление шумом и остальные
   настройки появятся через несколько секунд.

Если SyncPods сообщает, что Windows отклонила подпись драйвера, тестовый
режим выключен или Secure Boot ещё включён. Остальные неполадки видны в
диспетчере устройств, на устройстве *SyncPods AirPods control channel*.
Другие приложения со своим драйвером для той же службы (например, MagicPods)
конкурируют с ним: обслуживать AirPods может только один драйвер, поэтому
удалите другой или выберите драйвер в диспетчере устройств (*Обновить
драйвер → Найти драйверы на этом компьютере → Выбрать драйвер из списка*).

### Удалить и выйти из тестового режима

1. В PowerShell администратора, в той же папке:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\uninstall-test.ps1
   ```

   Скрипт удалит драйвер и тестовый сертификат.
2. Если включён BitLocker, снова приостановите его:
   `manage-bde -protectors -disable C: -RebootCount 3`.
3. Выполните `bcdedit /set testsigning off` от имени администратора и
   перезагрузитесь.
4. Снова включите Secure Boot в параметрах UEFI.

### Подписанный выпуск

Чтобы драйвер устанавливался без тестового режима, на нём нужна подпись
Microsoft. Microsoft подписывает драйверы для Windows 10 и 11 через свою
панель для оборудования (*attestation signing*). Для этого нужны платный
сертификат подписи кода с расширенной проверкой (EV) и учётная запись
разработчика оборудования Windows. Это план к выпуску; до тех пор драйвер —
для тестировщиков.

### Интерфейс

[`driver/windows/public.h`](../driver/windows/public.h) — весь интерфейс;
[`internal/platform/win/aapdriver.go`](../internal/platform/win/aapdriver.go)
— клиент в SyncPods.

- Каждая пара AirPods получает интерфейс устройства класса
  `{a0d34640-e062-4c8a-9290-c0a98d456e8e}`.
- `IOCTL_SYNCPODS_AAP_GET_INFO` возвращает версию интерфейса, адрес AirPods,
  PSM и, на открытом канале, MTU.
- Открытие `<путь интерфейса>\aap` открывает канал. Каждое чтение
  возвращает один пакет (буфер должен вмещать входящий MTU), каждая запись
  отправляет один пакет (не больше исходящего MTU); на асинхронном
  (overlapped) дескрипторе чтение и запись могут идти одновременно.
  Закрытие дескриптора закрывает канал. Когда канал закрывают AirPods,
  чтение и запись завершаются ошибкой (`ERROR_BROKEN_PIPE`).

### Собрать самому

CI собирает драйвер при каждом запуске (задача *Windows driver* в
[`.github/workflows/build.yml`](../.github/workflows/build.yml)). Для
локальной сборки установите Visual Studio 2022 с нагрузкой *Разработка
классических приложений на C++*, Windows SDK и Windows Driver Kit (WDK) той же
версии, затем в *Developer PowerShell*:

```powershell
msbuild driver\windows\SyncPodsAAP.vcxproj /p:Configuration=Release /p:Platform=x64
```

Пакет драйвера (`SyncPodsAAP.inf`, `.sys`, `.cat`) появится в
`driver\windows\build\x64\Release\SyncPodsAAP\`. Для компьютеров на ARM
укажите `/p:Platform=ARM64`.
