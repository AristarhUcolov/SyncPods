//go:build windows

package win

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/AristarhUcolov/SyncPods/driver"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// The driver setup (Settings → SyncPods driver). Until Microsoft signs the
// driver, Windows loads it only in test mode, so the setup walks through what
// docs/DRIVER.md describes: Secure Boot off (the user switches it in the UEFI
// settings; SyncPods can only restart into them), test mode on, the driver
// signed with a certificate made on this computer, and the same way back. The
// steps that need administrator rights run in a second, elevated SyncPods
// (driverhelper.go).

// driverFileNames is the driver package, one per architecture.
var driverFileNames = []string{"SyncPodsAAP.inf", "SyncPodsAAP.sys", "SyncPodsAAP.cat"}

// driverArch names the driver build this computer needs: "x64", "arm64", or
// "" when there is none. It goes by the computer, not by this program: an x64
// SyncPods also runs on ARM computers, whose drivers are ARM64.
func driverArch() string {
	var process, native uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native); err == nil {
		switch native {
		case 0x8664: // IMAGE_FILE_MACHINE_AMD64
			return "x64"
		case 0xAA64: // IMAGE_FILE_MACHINE_ARM64
			return "arm64"
		}
		return ""
	}
	switch runtime.GOARCH {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	}
	return ""
}

// driverFiles is the driver package this build carries for arch.
func driverFiles(arch string) (fs.FS, bool) {
	if arch == "" {
		return nil, false
	}
	sub, err := fs.Sub(driver.Windows, "windows/dist/"+arch)
	if err != nil {
		return nil, false
	}
	for _, name := range driverFileNames {
		if _, err := fs.Stat(sub, name); err != nil {
			return nil, false
		}
	}
	return sub, true
}

// systemTool is the path of a program in System32: the 64-bit one, also for a
// 32-bit SyncPods.
func systemTool(name string) string {
	dir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		dir = `C:\Windows`
	}
	sub := "System32"
	var process, native uint16
	if windows.IsWow64Process2(windows.CurrentProcess(), &process, &native) == nil && process != 0 {
		sub = "Sysnative"
	}
	return filepath.Join(dir, sub, name)
}

// secureBoot is "on", "off", or "none" when the computer has no Secure Boot.
func secureBoot() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, registry.QUERY_VALUE)
	if err != nil {
		return "none"
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("UEFISecureBootEnabled")
	switch {
	case err != nil:
		return "none"
	case v != 0:
		return "on"
	}
	return "off"
}

// codeIntegrityTestSign is CODEINTEGRITY_OPTION_TESTSIGN.
const codeIntegrityTestSign = 0x2

// testMode reports whether Windows started in test mode.
func testMode() bool {
	var info struct {
		Length  uint32
		Options uint32
	}
	info.Length = uint32(unsafe.Sizeof(info))
	if windows.NtQuerySystemInformation(windows.SystemCodeIntegrityInformation, unsafe.Pointer(&info), info.Length, nil) == nil {
		return info.Options&codeIntegrityTestSign != 0
	}
	// The options Windows started with say it too.
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("SystemStartOptions")
	return strings.Contains(strings.ToUpper(v), "TESTSIGNING")
}

// What the next restart changes is kept in a volatile registry key: Windows
// drops it when the user signs out or the computer restarts.
const (
	restartKey        = `Software\SyncPods`
	restartValue      = "Restart"
	regOptionVolatile = 0x1
)

var procRegCreateKeyExW = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegCreateKeyExW")

func setRestartPending(v string) error {
	path, err := windows.UTF16PtrFromString(restartKey)
	if err != nil {
		return err
	}
	var h syscall.Handle
	r, _, _ := procRegCreateKeyExW.Call(uintptr(registry.CURRENT_USER), uintptr(unsafe.Pointer(path)), 0, 0,
		regOptionVolatile, uintptr(registry.SET_VALUE), 0, uintptr(unsafe.Pointer(&h)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	k := registry.Key(h)
	defer k.Close()
	if v == "" {
		if err := k.DeleteValue(restartValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return k.SetStringValue(restartValue, v)
}

func restartPending() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, restartKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(restartValue)
	return v
}

// driverVersion is the DriverVer of an INF: year, month, day and the four
// version fields. stampinf stamps every build with its date and time, so a
// later build has a greater one.
type driverVersion [7]uint32

func (v driverVersion) newer(than driverVersion) bool {
	for i := range v {
		if v[i] != than[i] {
			return v[i] > than[i]
		}
	}
	return false
}

// driverVer reads the DriverVer line of an INF: "12/19/2026,22.20.36.114".
func driverVer(r io.Reader) (driverVersion, bool) {
	var v driverVersion
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		key, val, ok := strings.Cut(sc.Text(), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "DriverVer") {
			continue
		}
		val, _, _ = strings.Cut(val, ";")
		date, ver, ok := strings.Cut(strings.TrimSpace(val), ",")
		d := strings.Split(strings.TrimSpace(date), "/")
		if !ok || len(d) != 3 {
			return v, false
		}
		parts := append([]string{d[2], d[0], d[1]}, strings.Split(strings.TrimSpace(ver), ".")...)
		if len(parts) != len(v) {
			return v, false
		}
		limits := driverVersion{9999, 12, 31, 65535, 65535, 65535, 65535}
		for i, p := range parts {
			x, err := strconv.ParseUint(strings.TrimSpace(p), 10, 32)
			if err != nil || x > uint64(limits[i]) {
				return v, false
			}
			v[i] = uint32(x)
		}
		return v, true
	}
	return v, false
}

// installedDriverVer is the newest version of the driver in the driver store,
// the one Windows picks.
func installedDriverVer() (driverVersion, bool) {
	dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(systemTool("x")), "DriverStore", "FileRepository", "syncpodsaap.inf_*"))
	var best driverVersion
	found := false
	for _, dir := range dirs {
		f, err := os.Open(filepath.Join(dir, "SyncPodsAAP.inf"))
		if err != nil {
			continue
		}
		v, ok := driverVer(f)
		f.Close()
		if ok && (!found || v.newer(best)) {
			best, found = v, true
		}
	}
	return best, found
}

// DriverStatus implements platform.DriverSetup.
func (b *Backend) DriverStatus() platform.DriverStatus {
	// Installed: the service and a package in the driver store, in case
	// Windows keeps the service after the last package is removed.
	installed, inStore := installedDriverVer()
	st := platform.DriverStatus{
		SecureBoot: secureBoot(),
		TestMode:   testMode(),
		Installed:  inStore && aapDriverInstalled(),
	}
	if files, ok := driverFiles(driverArch()); ok {
		st.Bundled = true
		if st.Installed {
			if f, err := files.Open("SyncPodsAAP.inf"); err == nil {
				mine, ok := driverVer(f)
				f.Close()
				st.Update = ok && mine.newer(installed)
			}
		}
	}
	switch p := restartPending(); {
	case p == "testmode-on" && !st.TestMode, p == "testmode-off" && st.TestMode:
		st.Restart = p
	}
	for _, n := range aapNodes() {
		st.Paired = true
		if !n.Present || n.Service == "" {
			continue
		}
		if strings.EqualFold(n.Service, aapDriverService) {
			if n.Problem != 0 && st.Problem == 0 {
				st.Problem = int(n.Problem)
			}
		} else if st.Other == "" {
			st.Other = n.Service
		}
	}
	return st
}

// DriverAction implements platform.DriverSetup.
func (b *Backend) DriverAction(ctx context.Context, action string) error {
	switch action {
	case platform.DriverRestart:
		// Like Start → Restart: programs with unsaved work may still ask.
		return hiddenCommand(systemTool("shutdown.exe"), "/r", "/t", "0").Run()
	case platform.DriverFirmware, platform.DriverTestMode, platform.DriverInstall, platform.DriverRemove:
	default:
		return fmt.Errorf("unknown driver setup step %q", action)
	}
	wasTestMode := testMode() || restartPending() == "testmode-on"
	if err := runDriverHelper(ctx, b, action); err != nil {
		return err
	}
	var pending string
	switch action {
	case platform.DriverTestMode:
		pending = "testmode-on"
	case platform.DriverRemove:
		if wasTestMode && secureBoot() != "on" {
			pending = "testmode-off"
		}
	default:
		pending = restartPending()
	}
	if err := setRestartPending(pending); err != nil {
		b.log.Warn("cannot note the restart the driver setup waits for", "err", err)
	}
	b.recheckAAPDriver()
	return nil
}

// recheckAAPDriver looks at the driver now rather than at the next poll, so
// that an installed driver opens the control channel at once.
func (b *Backend) recheckAAPDriver() {
	b.mu.Lock()
	events := b.events
	b.mu.Unlock()
	if events != nil {
		b.updateAAPDriver(context.Background(), aapNodes(), events)
	}
}

// Exit codes of the elevated helper (DriverHelper).
const (
	helperOK         = 0
	helperFailed     = 1
	helperUsage      = 2
	helperNotAdmin   = 3
	helperSecureBoot = 10
	helperTestMode   = 11
	helperMissing    = 12
	helperFirmware   = 13
	helperBitLocker  = 14
)

// helperErrors names the exit codes as platform.DriverError codes.
var helperErrors = map[uint32]string{
	helperSecureBoot: "secure-boot",
	helperTestMode:   "test-mode",
	helperMissing:    "missing",
	helperFirmware:   "firmware",
	helperBitLocker:  "bitlocker",
}

// runDriverHelper starts this program again with administrator rights to
// run one step (Windows asks the user), waits for it and reads its log.
func runDriverHelper(ctx context.Context, b *Backend, action string) error {
	exe, err := os.Executable()
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: err.Error()}
	}
	// The helper writes to this file through a copy of the handle, so it
	// never opens a path that another program could have redirected.
	logFile, err := os.CreateTemp("", "syncpods-driver-*.log")
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: err.Error()}
	}
	defer func() {
		logFile.Close()
		os.Remove(logFile.Name())
	}()
	params := fmt.Sprintf("--driver-setup %s --driver-log %d:%d", action, windows.GetCurrentProcessId(), logFile.Fd())
	code, err := runElevated(ctx, exe, params)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return platform.ErrCancelled
	}
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: err.Error()}
	}
	var out []byte
	if _, err := logFile.Seek(0, io.SeekStart); err == nil {
		out, _ = io.ReadAll(io.LimitReader(logFile, 1<<20))
	}
	text := strings.TrimSpace(string(out))
	b.log.Info("driver setup", "step", action, "exit", code, "log", text)
	if code == helperOK {
		return nil
	}
	name := helperErrors[code]
	if name == "" {
		name = "failed"
	}
	detail := ""
	if i := strings.LastIndex(text, "\nerror: "); i >= 0 {
		detail = text[i+len("\nerror: "):]
	} else if strings.HasPrefix(text, "error: ") {
		detail = text[len("error: "):]
	}
	if code == helperNotAdmin && detail == "" {
		detail = "not running as administrator"
	}
	return &platform.DriverError{Code: name, Detail: detail}
}

// SHELLEXECUTEINFOW
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       windows.Handle
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    windows.Handle
	idList     uintptr
	class      *uint16
	keyClass   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	seeMaskFlagNoUI       = 0x00000400
	coinitDisableOLE1DDE  = 0x4
)

var procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// runElevated runs exe with administrator rights and returns its exit code.
// Windows asks the user first: ERROR_CANCELLED when they decline.
func runElevated(ctx context.Context, exe, params string) (uint32, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|coinitDisableOLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	args, err := windows.UTF16PtrFromString(params)
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{
		mask:       seeMaskNoCloseProcess | seeMaskNoAsync | seeMaskFlagNoUI,
		verb:       verb,
		file:       file,
		parameters: args,
		show:       windows.SW_HIDE,
	}
	info.size = uint32(unsafe.Sizeof(info))
	if r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if errno, ok := e.(syscall.Errno); ok && errno != 0 {
			return 0, errno
		}
		return 0, errors.New("ShellExecuteEx failed")
	}
	if info.process == 0 {
		return 0, errors.New("the elevated SyncPods did not start")
	}
	defer windows.CloseHandle(info.process)
	for {
		ev, err := windows.WaitForSingleObject(info.process, 500)
		if err != nil {
			return 0, err
		}
		if ev == windows.WAIT_OBJECT_0 {
			break
		}
		if ctx.Err() != nil {
			// SyncPods is quitting; the helper finishes on its own.
			return 0, ctx.Err()
		}
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return 0, err
	}
	return code, nil
}
