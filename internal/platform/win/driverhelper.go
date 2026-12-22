//go:build windows

package win

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/AristarhUcolov/SyncPods/driver"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

//go:embed bitlocker.ps1
var bitlockerScript []byte

// DriverHelper runs one step of the driver setup with administrator rights
// and returns the exit code. SyncPods starts a second copy of itself for it,
// elevated, with --driver-setup (runDriverHelper). logRef is "<pid>:<handle>":
// the log file of the first copy, which this one writes to.
func DriverHelper(action, logRef string) int {
	w := parentLog(logRef)
	defer w.Close()
	h := &helper{w: w}
	h.logf("SyncPods driver setup: %s", action)
	if !windows.GetCurrentProcessToken().IsElevated() {
		h.logf("error: not running as administrator")
		return helperNotAdmin
	}
	var err error
	switch action {
	case platform.DriverFirmware:
		err = h.stepFirmware()
	case platform.DriverTestMode:
		err = h.stepTestMode()
	case platform.DriverInstall:
		err = h.stepInstall()
	case platform.DriverRemove:
		err = h.stepRemove()
	default:
		h.logf("error: unknown step %q", action)
		return helperUsage
	}
	if err == nil {
		h.logf("done")
		return helperOK
	}
	var de *platform.DriverError
	if !errors.As(err, &de) {
		de = &platform.DriverError{Code: "failed", Detail: err.Error()}
	}
	detail := de.Detail
	if detail == "" {
		detail = de.Code
	}
	h.logf("error: %s", detail)
	for code, name := range helperErrors {
		if name == de.Code {
			return int(code)
		}
	}
	return helperFailed
}

// parentLog opens the log file of the SyncPods that started this one: ref
// is "<pid>:<handle>", an open handle in that process. Nothing is logged when
// that fails.
func parentLog(ref string) io.WriteCloser {
	pidText, handleText, _ := strings.Cut(ref, ":")
	pid, err1 := strconv.ParseUint(pidText, 10, 32)
	handle, err2 := strconv.ParseUint(handleText, 10, 64)
	if err1 != nil || err2 != nil {
		return nopLog{}
	}
	proc, err := windows.OpenProcess(windows.PROCESS_DUP_HANDLE, false, uint32(pid))
	if err != nil {
		return nopLog{}
	}
	defer windows.CloseHandle(proc)
	var h windows.Handle
	if err := windows.DuplicateHandle(proc, windows.Handle(handle), windows.CurrentProcess(), &h, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nopLog{}
	}
	if t, err := windows.GetFileType(h); err != nil || t != windows.FILE_TYPE_DISK {
		windows.CloseHandle(h)
		return nopLog{}
	}
	return os.NewFile(uintptr(h), "driver-setup.log")
}

type nopLog struct{}

func (nopLog) Write(p []byte) (int, error) { return len(p), nil }
func (nopLog) Close() error                { return nil }

type helper struct{ w io.Writer }

func (h *helper) logf(format string, args ...any) { fmt.Fprintf(h.w, format+"\n", args...) }

// stepFirmware restarts into the UEFI settings.
func (h *helper) stepFirmware() error {
	if err := h.pauseBitLocker(3); err != nil {
		return err
	}
	if _, err := h.run(time.Minute, "shutdown /r /fw", systemTool("shutdown.exe"), "/r", "/fw", "/t", "0"); err != nil {
		return &platform.DriverError{Code: "firmware", Detail: "Windows could not restart into the UEFI settings"}
	}
	return nil
}

// stepTestMode turns test mode on, from the next restart.
func (h *helper) stepTestMode() error {
	if testMode() {
		h.logf("Test mode is on already.")
		return nil
	}
	if secureBoot() == "on" {
		return &platform.DriverError{Code: "secure-boot", Detail: "Secure Boot is on"}
	}
	if err := h.pauseBitLocker(2); err != nil {
		return err
	}
	if _, err := h.run(time.Minute, "bcdedit /set {current} testsigning on", systemTool("bcdedit.exe"), "/set", "{current}", "testsigning", "on"); err != nil {
		return &platform.DriverError{Code: "failed", Detail: "bcdedit could not turn test mode on"}
	}
	return nil
}

// stepInstall signs the driver this build carries with a certificate made on
// this computer and installs it (install-test.ps1).
func (h *helper) stepInstall() error {
	if !testMode() {
		return &platform.DriverError{Code: "test-mode", Detail: "Windows did not start in test mode"}
	}
	arch := driverArch()
	files, ok := driverFiles(arch)
	if !ok {
		return &platform.DriverError{Code: "missing", Detail: "this build of SyncPods does not carry the driver for this computer"}
	}
	dir, err := privateDir()
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: "no folder for the driver: " + err.Error()}
	}
	defer os.RemoveAll(dir)
	script, err := writeEmbedded(dir, "install-test.ps1", driver.Windows, "windows/install-test.ps1")
	if err == nil {
		err = os.Mkdir(filepath.Join(dir, arch), 0o700)
	}
	for _, name := range driverFileNames {
		if err == nil {
			_, err = writeEmbedded(filepath.Join(dir, arch), name, files, name)
		}
	}
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: "cannot unpack the driver: " + err.Error()}
	}
	if out, err := h.powershellFile(5*time.Minute, script, "-Path", filepath.Join(dir, arch)); err != nil {
		return &platform.DriverError{Code: "failed", Detail: scriptError(out, "the install script failed")}
	}
	return nil
}

// stepRemove removes the driver and its certificate (uninstall-test.ps1) and
// turns test mode off.
func (h *helper) stepRemove() error {
	dir, err := privateDir()
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: "no folder for the script: " + err.Error()}
	}
	defer os.RemoveAll(dir)
	script, err := writeEmbedded(dir, "uninstall-test.ps1", driver.Windows, "windows/uninstall-test.ps1")
	if err != nil {
		return &platform.DriverError{Code: "failed", Detail: "cannot unpack the script: " + err.Error()}
	}
	if out, err := h.powershellFile(5*time.Minute, script); err != nil {
		return &platform.DriverError{Code: "failed", Detail: scriptError(out, "the remove script failed")}
	}
	if secureBoot() == "on" {
		// bcdedit can't change it, and Windows ignores test mode anyway.
		h.logf("Secure Boot is on: test mode has no effect.")
		return nil
	}
	if err := h.pauseBitLocker(2); err != nil {
		return err
	}
	if _, err := h.run(time.Minute, "bcdedit /set {current} testsigning off", systemTool("bcdedit.exe"), "/set", "{current}", "testsigning", "off"); err != nil {
		return &platform.DriverError{Code: "failed", Detail: "bcdedit could not turn test mode off"}
	}
	return nil
}

// pauseBitLocker pauses BitLocker on the system drive for the next restarts
// (bitlocker.ps1), if it protects the drive.
func (h *helper) pauseBitLocker(restarts int) error {
	dir, err := privateDir()
	if err != nil {
		return &platform.DriverError{Code: "bitlocker", Detail: "no folder for the script: " + err.Error()}
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "bitlocker.ps1")
	if err := os.WriteFile(path, bitlockerScript, 0o600); err != nil {
		return &platform.DriverError{Code: "bitlocker", Detail: err.Error()}
	}
	if out, err := h.powershellFile(2*time.Minute, path, "-Restarts", strconv.Itoa(restarts)); err != nil {
		return &platform.DriverError{Code: "bitlocker", Detail: scriptError(out, "BitLocker could not be paused")}
	}
	return nil
}

// powershellFile runs a script with Windows PowerShell.
func (h *helper) powershellFile(timeout time.Duration, script string, args ...string) (string, error) {
	return h.run(timeout, filepath.Base(script)+" "+strings.Join(args, " "),
		systemTool(`WindowsPowerShell\v1.0\powershell.exe`),
		append([]string{"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script}, args...)...)
}

// run runs a program without a window, logs what it printed and returns it.
func (h *helper) run(timeout time.Duration, label, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := hiddenCommandContext(ctx, name, args...).CombinedOutput()
	text := strings.TrimSpace(consoleText(out))
	h.logf("> %s", label)
	if text != "" {
		h.logf("%s", text)
	}
	if err != nil {
		h.logf("(%v)", err)
	}
	return text, err
}

// scriptError is the "error: ..." line a script printed when it failed.
func scriptError(out, fallback string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if msg, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "error: "); ok && msg != "" {
			return msg
		}
	}
	return fallback
}

func hiddenCommand(name string, args ...string) *exec.Cmd {
	return hiddenCommandContext(context.Background(), name, args...)
}

func hiddenCommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

// consoleText turns what a program printed into text. Console programs
// print to a pipe in the OEM code page, and so does Windows PowerShell (866 on
// a Russian Windows, UTF-8 on one set to UTF-8).
func consoleText(b []byte) string {
	return strings.ReplaceAll(fromCodePage(b, cpOEM), "\r", "")
}

// cpOEM is CP_OEMCP, the system's OEM code page.
const cpOEM = 1

func fromCodePage(b []byte, cp uint32) string {
	if len(b) == 0 {
		return ""
	}
	n, err := windows.MultiByteToWideChar(cp, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return strings.ToValidUTF8(string(b), "?")
	}
	u := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(cp, 0, &b[0], int32(len(b)), &u[0], n); err != nil {
		return strings.ToValidUTF8(string(b), "?")
	}
	return string(utf16.Decode(u))
}

// privateDir makes a folder in the Windows temporary folder that only
// administrators and the system can open, for the files the helper signs and
// installs: no other program can swap them in the meantime. Remove it with
// os.RemoveAll.
func privateDir() (string, error) {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return "", err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	root, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return "", err
	}
	for range 8 {
		var r [8]byte
		if _, err := rand.Read(r[:]); err != nil {
			return "", err
		}
		dir := filepath.Join(root, "Temp", "SyncPods-"+hex.EncodeToString(r[:]))
		p, err := windows.UTF16PtrFromString(dir)
		if err != nil {
			return "", err
		}
		err = windows.CreateDirectory(p, sa)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return "", err
		}
	}
	return "", errors.New("no free folder name")
}

// writeEmbedded copies a file of fsys into dir.
func writeEmbedded(dir, name string, fsys fs.FS, src string) (string, error) {
	b, err := fs.ReadFile(fsys, src)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	return path, os.WriteFile(path, b, 0o600)
}
