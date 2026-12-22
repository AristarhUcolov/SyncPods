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
> awareness, exact battery, head tracking and the other settings work. Until
> Microsoft signs the driver, Windows loads it only in *test mode*, with
> Secure Boot off: SyncPods sets that up itself and undoes it just as easily.
> Without the driver SyncPods works as before: battery, ear detection,
> auto-pause and the pop-up come from the AirPods' broadcasts.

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
- SyncPods asks for administrator rights only for the steps that change the
  system, and Windows asks you each time. For such a step SyncPods starts a
  second copy of itself with those rights, which unpacks the scripts and the
  driver into a folder that only administrators can open and deletes the
  folder when it is done.

### Install from SyncPods

SyncPods for Windows from the
[releases page](https://github.com/AristarhUcolov/SyncPods/releases) carries
the driver and sets everything up itself: open *Settings → SyncPods driver*,
or press *Set up the driver* where SyncPods says that the driver is needed.
Windows asks for administrator rights at each step that changes the system.

1. **Read the warnings and confirm them.** Secure Boot guards Windows against
   malware that starts before Windows does; it stays off while you use the
   driver. *Test Mode* shows in the corner of the desktop. Games whose
   anti-cheat needs Secure Boot or refuses test mode won't start (Valorant and
   FACEIT, for example). On a work or school computer, ask its administrator
   first.
2. **Turn Secure Boot off.** SyncPods restarts the computer into its UEFI
   settings. Find *Secure Boot* (often under *Boot* or *Security*), set it to
   *Disabled*, then save and exit (often F10). Only you can do this: Windows
   can't change Secure Boot.
3. **Turn test mode on.** It takes effect after a restart: choose *Restart*,
   not *Shut down*.
4. **Install the driver.** SyncPods signs it with a certificate made on this
   computer, deletes the certificate's private key and installs the driver.
   The AirPods connect to it in a few seconds.

**BitLocker.** If the system drive is encrypted (BitLocker or *Device
encryption*), turning Secure Boot or test mode on or off can make Windows ask
for the recovery key at the next start. So before each of these steps SyncPods
pauses the encryption for the next few restarts (three before the UEFI
settings, two before test mode changes:
[`bitlocker.ps1`](../internal/platform/win/bitlocker.ps1)), and Windows
resumes it by itself afterwards. If SyncPods can't pause it, the step changes
nothing. Save the recovery key anyway: if you sign in to Windows with a
Microsoft account, it is at
[account.microsoft.com/devices/recoverykey](https://account.microsoft.com/devices/recoverykey),
and `manage-bde -protectors -get C:` in an administrator terminal shows it too.

When a new version of SyncPods brings a newer driver, the same page offers to
update it. *Install again* helps when the driver stops working, for example
after a Windows update.

### Remove it and turn test mode off

*Settings → SyncPods driver → Remove the driver* removes the driver and its
certificate and turns test mode off from the next restart. *Restart to UEFI*
on the same page lets you turn Secure Boot back on at that restart: set it to
*Enabled*, then save and exit. Until the driver works, *Changed your mind?* on
that page undoes what the setup has done so far.

### Install by hand

The releases page also has the driver alone,
`SyncPods-<version>-windows-driver.zip`: the driver for `x64` and `arm64`, the
scripts and this guide. Builds of the driver newer than the last release are
on the project's [Actions page](https://github.com/AristarhUcolov/SyncPods/actions)
(artifact `windows-driver` of a *Build* run; it needs a GitHub account). You
need administrator rights and about ten minutes.

1. **BitLocker.** If your system drive is encrypted (BitLocker or *Device
   encryption*), changing Secure Boot can make Windows ask for the recovery
   key at the next start. Save the key first: in an administrator terminal,
   `manage-bde -protectors -get C:` shows it, or find it at
   [account.microsoft.com/devices/recoverykey](https://account.microsoft.com/devices/recoverykey).
   Then pause BitLocker for the next three restarts:
   `manage-bde -protectors -disable C: -RebootCount 3`.
2. **Turn Secure Boot off.** *Settings → System → Recovery → Advanced
   startup → Restart now → Troubleshoot → Advanced options → UEFI Firmware
   Settings*, then find *Secure Boot* (often under *Boot* or *Security*) and
   disable it. `Confirm-SecureBootUEFI` in an administrator PowerShell then
   answers `False`.
3. **Turn test mode on.** In an administrator terminal run
   `bcdedit /set testsigning on` and restart. *Test Mode* now shows in the
   corner of the desktop. If bcdedit says the value is protected by Secure
   Boot policy, Secure Boot is still on.
4. **Install.** Open an administrator PowerShell in the unpacked folder and run

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\install-test.ps1
   ```

   The script signs the driver with a new test certificate, trusts that
   certificate on this PC only, replaces earlier builds of the driver and
   installs this one.
5. Connect the AirPods and open SyncPods. The noise control and the other
   settings appear in a few seconds.

If SyncPods says that Windows refused the driver's signature, test mode is
off or Secure Boot is still on. Any other problem shows in Device Manager,
on the *SyncPods AirPods control channel* device. Other apps that bring their
own driver for the same service (MagicPods, for example) compete with it:
only one driver can serve the AirPods at a time, so remove the other one, or
pick the driver in Device Manager (*Update driver → Browse my computer →
Let me pick*).

To remove it by hand:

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

With Secure Boot on and without test mode, Windows loads a driver only when
Microsoft has signed it, and no installer can get around that: Windows checks
the signature itself every time it loads a driver. Since Windows 10 version
1607, a new kernel driver needs Microsoft's own signature.

Microsoft signs drivers for free in Partner Center (*attestation signing*),
but only for a registered developer, which takes:

1. **An extended validation (EV) code signing certificate**: a few hundred
   dollars a year, with its key on a hardware token or in a cloud HSM. EV
   certificates are issued to organizations; some certificate authorities
   also issue them to sole proprietors.
2. **The Windows Hardware Developer Program** in Partner Center: free, but
   registration needs that EV certificate
   ([Microsoft's requirements](https://learn.microsoft.com/windows-hardware/drivers/dashboard/hardware-program-register)).

CI already builds what Microsoft asks for: every run of the *Build* workflow
has the `driver-attestation` artifact, with one cabinet per architecture
(`SyncPodsAAP-x64.cab`, `SyncPodsAAP-arm64.cab`). Each holds the driver package
(`.inf`, `.sys`, `.cat`) and its symbols (`.pdb`) in a `SyncPodsAAP` folder.
Each cabinet is signed with the certificate

```powershell
signtool sign /fd sha256 /tr <timestamp server> /td sha256 /sha1 <certificate thumbprint> SyncPodsAAP-x64.cab
```

and submitted in Partner Center as new hardware, asking for the Windows 10
and Windows 11 signatures (x64 or ARM64). Microsoft returns the driver with
its signature, and SyncPods can then install it in one step, with Secure Boot
on and without test mode. Microsoft describes attestation signing as meant for
testing: such drivers don't go out through Windows Update, and they load on
the desktop editions of Windows 10 and 11, not on Windows Server. That is all
SyncPods needs
([attestation signing](https://learn.microsoft.com/windows-hardware/drivers/dashboard/code-signing-attestation)).

The certificate is the only cost. SyncPods is free: if you would like the
driver to install in one click, your support helps pay for it (see
*Support the project* in the [README](../README.md#support-the-project)).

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
ARM PCs. For a SyncPods that carries your build of the driver, copy the
package to `driver\windows\dist\x64` (and `arm64`) before you build SyncPods:
see [`driver/windows/dist/README.md`](../driver/windows/dist/README.md).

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
> остальные настройки. Пока драйвер не подписан Microsoft, Windows загружает
> его только в *тестовом режиме*, с выключенным Secure Boot: SyncPods
> настраивает это сам и так же легко всё возвращает. Без драйвера SyncPods
> работает как прежде: заряд, датчики уха, автопауза и окно при открытии
> кейса приходят из трансляций AirPods.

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
- Права администратора SyncPods просит только для шагов, которые меняют
  систему, и каждый раз Windows спрашивает вас. Для такого шага SyncPods
  запускает вторую свою копию с этими правами: она распаковывает скрипты и
  драйвер в папку, которую могут открыть только администраторы, и после
  работы удаляет эту папку.

### Установить из SyncPods

SyncPods для Windows со [страницы релизов](https://github.com/AristarhUcolov/SyncPods/releases)
содержит драйвер и всё настраивает сам: откройте *Настройки → Драйвер
SyncPods* или нажмите *Установить драйвер* там, где SyncPods пишет, что нужен
драйвер. На каждом шаге, который меняет систему, Windows спросит права
администратора.

1. **Прочитайте предупреждения и подтвердите их.** Secure Boot защищает
   Windows от вредоносных программ, которые запускаются раньше неё; пока вы
   пользуетесь драйвером, он остаётся выключенным. В углу рабочего стола
   появится надпись *Тестовый режим*. Игры, чей античит требует Secure Boot
   или не работает в тестовом режиме, не запустятся (например, Valorant и
   FACEIT). На рабочем или учебном компьютере сначала спросите
   администратора.
2. **Отключите Secure Boot.** SyncPods перезагрузит компьютер в параметры
   UEFI. Найдите *Secure Boot* (обычно в разделе *Boot* или *Security*),
   выберите *Disabled*, затем сохраните и выйдите (часто F10). Это можете
   сделать только вы: Windows не умеет менять Secure Boot.
3. **Включите тестовый режим.** Он начинает действовать после перезагрузки:
   выберите *Перезагрузка*, а не *Завершение работы*.
4. **Установите драйвер.** SyncPods подпишет его сертификатом, созданным на
   этом компьютере, удалит закрытый ключ сертификата и установит драйвер.
   AirPods подключатся к нему через несколько секунд.

**BitLocker.** Если системный диск зашифрован (BitLocker или *Шифрование
устройства*), после включения или выключения Secure Boot или тестового
режима Windows может запросить ключ восстановления при следующем запуске.
Поэтому перед каждым таким шагом SyncPods приостанавливает шифрование на
несколько следующих перезагрузок (на три — перед параметрами UEFI, на две —
перед изменением тестового режима:
[`bitlocker.ps1`](../internal/platform/win/bitlocker.ps1)), а потом Windows
сама его возобновляет. Если приостановить не получается, шаг ничего не
меняет. Ключ восстановления всё равно сохраните: если вы входите в Windows с
учётной записью Microsoft, он есть на
[account.microsoft.com/devices/recoverykey](https://account.microsoft.com/devices/recoverykey),
а в терминале администратора его показывает `manage-bde -protectors -get C:`.

Когда новая версия SyncPods приносит более новый драйвер, та же страница
предлагает его обновить. *Установить заново* помогает, если драйвер перестал
работать, например после обновления Windows.

### Удалить и выключить тестовый режим

*Настройки → Драйвер SyncPods → Удалить драйвер* удаляет драйвер и его
сертификат и выключает тестовый режим со следующей перезагрузки. Кнопка
*Перезагрузить в UEFI* на той же странице позволяет при этой перезагрузке
снова включить Secure Boot: выберите *Enabled*, затем сохраните и выйдите.
Пока драйвер не заработал, раздел *Передумали?* на той же странице отменяет
то, что мастер уже сделал.

### Установить вручную

На странице релизов есть и отдельный драйвер,
`SyncPods-<версия>-windows-driver.zip`: драйвер для `x64` и `arm64`, скрипты
и это руководство. Сборки драйвера новее последнего релиза — на
[странице Actions](https://github.com/AristarhUcolov/SyncPods/actions)
проекта (артефакт `windows-driver` запуска *Build*; нужна учётная запись
GitHub). Понадобятся права администратора и минут десять.

1. **BitLocker.** Если системный диск зашифрован (BitLocker или
   *Шифрование устройства*), после изменения Secure Boot Windows может
   запросить ключ восстановления при следующем запуске. Сначала сохраните
   ключ: в терминале администратора его покажет
   `manage-bde -protectors -get C:`, либо найдите его на
   [account.microsoft.com/devices/recoverykey](https://account.microsoft.com/devices/recoverykey).
   Затем приостановите BitLocker на три следующих перезапуска:
   `manage-bde -protectors -disable C: -RebootCount 3`.
2. **Отключите Secure Boot.** *Параметры → Система → Восстановление →
   Расширенные параметры запуска → Перезагрузить сейчас → Поиск и устранение
   неисправностей → Дополнительные параметры → Параметры встроенного ПО UEFI*,
   затем найдите *Secure Boot* (обычно в разделе *Boot* или *Security*) и
   отключите. После этого `Confirm-SecureBootUEFI` в PowerShell
   администратора отвечает `False`.
3. **Включите тестовый режим.** В терминале администратора выполните
   `bcdedit /set testsigning on` и перезагрузитесь. В углу рабочего стола
   появится надпись *Тестовый режим*. Если bcdedit пишет, что значение
   защищено политикой безопасной загрузки, Secure Boot ещё включён.
4. **Установите.** Откройте PowerShell администратора в распакованной папке
   и выполните

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\install-test.ps1
   ```

   Скрипт подпишет драйвер новым тестовым сертификатом, добавит этот
   сертификат в доверенные только на этом компьютере, заменит прежние сборки
   драйвера и установит эту.
5. Подключите AirPods и откройте SyncPods. Управление шумом и остальные
   настройки появятся через несколько секунд.

Если SyncPods сообщает, что Windows отклонила подпись драйвера, тестовый
режим выключен или Secure Boot ещё включён. Остальные неполадки видны в
диспетчере устройств, на устройстве *SyncPods AirPods control channel*.
Другие приложения со своим драйвером для той же службы (например, MagicPods)
конкурируют с ним: обслуживать AirPods может только один драйвер, поэтому
удалите другой или выберите драйвер в диспетчере устройств (*Обновить
драйвер → Найти драйверы на этом компьютере → Выбрать драйвер из списка*).

Удалить вручную:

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

С включённым Secure Boot и без тестового режима Windows загружает драйвер,
только если его подписала Microsoft, и никакой установщик это не обходит:
Windows сама проверяет подпись при каждой загрузке драйвера. Начиная с
Windows 10 версии 1607 новому драйверу ядра нужна подпись самой Microsoft.

Microsoft подписывает драйверы бесплатно в Partner Center (*attestation
signing*), но только зарегистрированным разработчикам. Для этого нужны:

1. **Сертификат подписи кода с расширенной проверкой (EV)**: несколько сотен
   долларов в год, ключ хранится на аппаратном токене или в облачном HSM.
   EV-сертификаты выдают организациям; некоторые удостоверяющие центры —
   также индивидуальным предпринимателям.
2. **Программа для разработчиков оборудования Windows** в Partner Center:
   участие бесплатное, но для регистрации нужен этот EV-сертификат
   ([требования Microsoft](https://learn.microsoft.com/windows-hardware/drivers/dashboard/hardware-program-register)).

Всё, что просит Microsoft, CI уже собирает: в каждом запуске процесса *Build*
есть артефакт `driver-attestation` с CAB-архивом на каждую архитектуру
(`SyncPodsAAP-x64.cab`, `SyncPodsAAP-arm64.cab`). В каждом — пакет драйвера
(`.inf`, `.sys`, `.cat`) и его символы (`.pdb`) в папке `SyncPodsAAP`. Каждый
архив подписывается сертификатом

```powershell
signtool sign /fd sha256 /tr <сервер меток времени> /td sha256 /sha1 <отпечаток сертификата> SyncPodsAAP-x64.cab
```

и отправляется в Partner Center как новое оборудование с запросом подписей
для Windows 10 и Windows 11 (x64 или ARM64). Microsoft возвращает драйвер со
своей подписью, и тогда SyncPods сможет устанавливать его в один шаг, с
включённым Secure Boot и без тестового режима. Microsoft называет
attestation-подпись предназначенной для тестирования: такие драйверы не
распространяются через Центр обновления Windows и загружаются в настольных
выпусках Windows 10 и 11, но не в Windows Server. SyncPods этого достаточно
([attestation signing](https://learn.microsoft.com/windows-hardware/drivers/dashboard/code-signing-attestation)).

Сертификат — единственный расход. SyncPods бесплатен: если вы хотите, чтобы
драйвер ставился в один клик, ваша поддержка поможет за него заплатить (см.
*Поддержать проект* в [README](../README.md#поддержать-проект)).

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
укажите `/p:Platform=ARM64`. Чтобы SyncPods содержал вашу сборку драйвера,
перед сборкой SyncPods скопируйте пакет в `driver\windows\dist\x64` (и
`arm64`): см. [`driver/windows/dist/README.md`](../driver/windows/dist/README.md).
