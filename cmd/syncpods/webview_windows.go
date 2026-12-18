//go:build windows

package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

// WebView2 safety net.
//
// go-webview2 checks the 32-bit HRESULT of environment creation as a 64-bit
// value, so a failure goes unnoticed and it then dereferences the nil
// environment, which kills the whole process. Before its first Embed,
// SyncPods therefore creates an environment once with its own completion
// handler, which reads the HRESULT correctly, and only embeds when that
// worked. Otherwise it falls back to the browser / notifications.

var (
	ole32              = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")

	procPeekMessageW          = user32.NewProc("PeekMessageW")
	procMsgWaitForMultipleObj = user32.NewProc("MsgWaitForMultipleObjects")
)

const (
	coinitApartmentThreaded = 0x2
	wmQuit                  = 0x0012
	pmRemove                = 0x0001
	qsAllInput              = 0x04FF
	probeTimeout            = 20 * time.Second
)

// envHandler is a static COM object implementing
// ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler.
type envHandler struct{ vtbl *[4]uintptr }

var (
	envHandlerVtbl [4]uintptr
	envHandlerObj  = &envHandler{vtbl: &envHandlerVtbl}

	// Written by the callback, read by probeWebView2; both on the UI thread.
	probeDone bool
	probeHR   uint32
	probeEnv  uintptr
)

func init() {
	envHandlerVtbl = [4]uintptr{
		// QueryInterface: the loader only asks for this handler or IUnknown.
		syscall.NewCallback(func(this, iid, out uintptr) uintptr {
			if out != 0 {
				p := *(**uintptr)(unsafe.Pointer(&out))
				*p = this
			}
			return 0
		}),
		syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // AddRef: static object
		syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
		// Invoke(HRESULT errorCode, ICoreWebView2Environment *env)
		syscall.NewCallback(func(this, hr, env uintptr) uintptr {
			probeHR = uint32(hr)
			if int32(uint32(hr)) >= 0 && env != 0 {
				comCall(*(*unsafe.Pointer)(unsafe.Pointer(&env)), 1) // AddRef: kept until the first Embed is done
				probeEnv = env
			}
			probeDone = true
			return 0
		}),
	}
}

// webviewReady makes sure that a WebView2 environment can be created. The
// probe runs once; its environment is kept until release is called, so that
// the following Embed reuses the running browser process. Must run on the UI
// thread.
func (a *winApp) webviewReady(dataPath string) (release func(), ok bool) {
	switch a.webProbe {
	case 1:
		return func() {}, true
	case -1:
		return nil, false
	}
	err := a.probeWebView2(dataPath)
	if err != nil {
		a.log.Error("WebView2 cannot start, using the browser instead", "err", err)
		a.webProbe = -1
		return nil, false
	}
	a.webProbe = 1
	return func() {
		if probeEnv != 0 {
			comCall(*(*unsafe.Pointer)(unsafe.Pointer(&probeEnv)), 2) // Release
			probeEnv = 0
		}
	}, true
}

func (a *winApp) probeWebView2(dataPath string) error {
	dir, err := windows.UTF16PtrFromString(dataPath)
	if err != nil {
		return err
	}
	probeDone, probeHR, probeEnv = false, 0, 0
	res, err := webviewloader.CreateCoreWebView2EnvironmentWithOptions(nil, dir, 0, uintptr(unsafe.Pointer(envHandlerObj)))
	if err != nil {
		return fmt.Errorf("loader: %w", err)
	}
	if int32(uint32(res)) < 0 {
		return fmt.Errorf("CreateCoreWebView2EnvironmentWithOptions: HRESULT %08X", uint32(res))
	}

	// The completion arrives through this thread's message queue.
	a.embedding = true
	defer func() { a.embedding = false }()
	deadline := time.Now().Add(probeTimeout)
	var m msg
	for !probeDone {
		if time.Now().After(deadline) {
			return fmt.Errorf("no answer from WebView2 within %v", probeTimeout)
		}
		procMsgWaitForMultipleObj.Call(0, 0, 0, 100, qsAllInput)
		for !probeDone {
			r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			if m.Message == wmQuit {
				procPostQuitMessage.Call(m.WParam) // let the main loop see it
				return fmt.Errorf("quitting")
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	if int32(probeHR) < 0 || probeEnv == 0 {
		return fmt.Errorf("environment creation failed: HRESULT %08X", probeHR)
	}
	return nil
}
