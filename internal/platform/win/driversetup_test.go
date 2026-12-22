//go:build windows

package win

import (
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDriverVer(t *testing.T) {
	ver := func(inf string) driverVersion {
		t.Helper()
		v, ok := driverVer(strings.NewReader(inf))
		if !ok {
			t.Fatalf("no version in %q", inf)
		}
		return v
	}
	inf := "[Version]\r\nSignature   = \"$WINDOWS NT$\"\r\nDriverVer = 12/19/2026,22.20.36.114 ; stamped\r\n"
	a := ver(inf)
	if b := ver("DriverVer=12/19/2026,22.20.36.115"); !b.newer(a) || a.newer(b) {
		t.Error("a later build is not newer")
	}
	if b := ver("driverver = 01/02/2027,1.0.0.0"); !b.newer(a) {
		t.Error("a later date is not newer")
	}
	if b := ver("DriverVer = 12/20/2026,0.0.0.1"); !b.newer(a) {
		t.Error("the date does not come first")
	}
	for _, bad := range []string{"", "[Version]", "DriverVer = 12/19/2026", "DriverVer = 2026-12-19,1.0.0.0", "DriverVer = 12/19/2026,1.0.0", "DriverVer = 13/19/2026,1.0.0.0", "DriverVer = 12/19/2026,1.0.0.70000"} {
		if _, ok := driverVer(strings.NewReader(bad)); ok {
			t.Errorf("%q gave a version", bad)
		}
	}
}

func TestScriptError(t *testing.T) {
	out := "> install-test.ps1\nSigning...\nerror: pnputil could not install the driver (exit code 5).\n"
	if got := scriptError(out, "fallback"); got != "pnputil could not install the driver (exit code 5)." {
		t.Errorf("got %q", got)
	}
	if got := scriptError("all fine\n", "fallback"); got != "fallback" {
		t.Errorf("got %q", got)
	}
}

func TestConsoleText(t *testing.T) {
	if got := consoleText([]byte("plain\r\nerror: x\r\n")); got != "plain\nerror: x\n" {
		t.Errorf("got %q", got)
	}
	// Text in the OEM code page, as console programs and Windows PowerShell
	// print it to a pipe, comes back as it was.
	toOEM := windows.NewLazySystemDLL("kernel32.dll").NewProc("WideCharToMultiByte")
	for _, s := range []string{"error: Не удается найти путь", "error: café", "Ж"} {
		u, _ := windows.UTF16FromString(s)
		b := make([]byte, 4*len(u))
		var lossy int32
		const noBestFit = 0x400 // WC_NO_BEST_FIT_CHARS: no "e" for "é"
		n, _, _ := toOEM.Call(cpOEM, noBestFit, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1),
			uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, uintptr(unsafe.Pointer(&lossy)))
		if n == 0 || lossy != 0 {
			continue // this code page has no such letters
		}
		if got := consoleText(b[:n]); got != s {
			t.Errorf("%q came back as %q", s, got)
		}
	}
}

// TestDriverStatusHere reads this computer's state; it changes nothing.
func TestDriverStatusHere(t *testing.T) {
	sb := secureBoot()
	if sb != "on" && sb != "off" && sb != "none" {
		t.Errorf("Secure Boot %q", sb)
	}
	arch := driverArch()
	if arch != "x64" && arch != "arm64" && arch != "" {
		t.Errorf("architecture %q", arch)
	}
	_, bundled := driverFiles(arch)
	v, found := installedDriverVer()
	t.Logf("Secure Boot %s, test mode %v, arch %q, bundled %v, installed %v (version found %v, %v), restart %q",
		sb, testMode(), arch, bundled, aapDriverInstalled(), found, v, restartPending())
	t.Logf("status: %+v", (&Backend{}).DriverStatus())
	if !strings.HasSuffix(strings.ToLower(systemTool("bcdedit.exe")), `\system32\bcdedit.exe`) {
		t.Errorf("bcdedit at %s", systemTool("bcdedit.exe"))
	}
}
