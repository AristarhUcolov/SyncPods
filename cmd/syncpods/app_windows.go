//go:build windows

package main

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/AristarhUcolov/SyncPods/internal/assets"
	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/platform/win"
	"github.com/AristarhUcolov/SyncPods/internal/server"
	"github.com/AristarhUcolov/SyncPods/internal/tray"
)

// The Windows window layer. One locked UI thread owns a message-only
// dispatcher window, the tray icon and the WebView2 windows (main window and
// case-open pop-up). Other goroutines post work to it.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procShowWindow           = user32.NewProc("ShowWindow")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procIsIconic             = user32.NewProc("IsIconic")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procGetWindowRect        = user32.NewProc("GetWindowRect")
	procLoadImageW           = user32.NewProc("LoadImageW")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem      = user32.NewProc("GetDpiForSystem")
	procGetDpiForWindow      = user32.NewProc("GetDpiForWindow")
	procDwmSetWindowAttr     = dwmapi.NewProc("DwmSetWindowAttribute")
	procSetAppUserModelID    = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procGetModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmClose         = 0x0010
	wmGetMinMaxInfo = 0x0024
	wmMoving        = 0x0216
	wmDpiChanged    = 0x02E0
	wmApp           = 0x8000
	wmRun           = wmApp + 1

	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsClipChildren     = 0x02000000
	wsExToolWindow     = 0x00000080
	wsExTopmost        = 0x00000008

	swHide           = 0
	swShowNormal     = 1
	swShowNoActivate = 4
	swRestore        = 9

	csDropShadow = 0x00020000
	spiWorkArea  = 0x0030

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	hwndMessage = ^uintptr(2) // (HWND)-3
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

type rect struct{ Left, Top, Right, Bottom int32 }

type webWindow struct {
	kind string // "main" | "popup"
	hwnd uintptr
	web  *edge.Chromium
}

type winApp struct {
	eng   *core.Engine
	srv   *server.Server
	log   *slog.Logger
	opt   options
	webOK atomic.Bool

	ready    chan struct{}
	done     chan struct{}
	hinst    uintptr
	dispatch uintptr

	mu    sync.Mutex
	queue []func()

	// UI thread only:
	webProbe  int // WebView2 check: 0 not done, 1 works, -1 broken
	embedding bool
	windows   map[uintptr]*webWindow
	main      *webWindow
	popup     *webWindow
	theme     string
	quitting  bool
}

var theApp *winApp // the window procedure needs a global

func newApp(eng *core.Engine, srv *server.Server, log *slog.Logger, opt options) application {
	a := &winApp{
		eng: eng, srv: srv, log: log, opt: opt,
		ready:   make(chan struct{}),
		done:    make(chan struct{}),
		windows: map[uintptr]*webWindow{},
	}
	theApp = a
	if id, err := windows.UTF16PtrFromString(win.AppID); err == nil {
		procSetAppUserModelID.Call(uintptr(unsafe.Pointer(id)))
	}
	if !opt.browser {
		v, err := webviewloader.GetInstalledVersion()
		a.webOK.Store(err == nil && v != "")
		if !a.webOK.Load() {
			log.Warn("WebView2 runtime not found, using the browser", "err", err)
		} else {
			log.Info("WebView2", "version", v)
		}
	}
	go a.uiThread()
	<-a.ready
	return a
}

func (a *winApp) Run() { <-a.done }

// post runs f on the UI thread.
func (a *winApp) post(f func()) {
	a.mu.Lock()
	a.queue = append(a.queue, f)
	a.mu.Unlock()
	procPostMessageW.Call(a.dispatch, wmRun, 0, 0)
}

func (a *winApp) runQueue() {
	if a.embedding {
		return // runs again when the nested loop of Embed is over
	}
	a.mu.Lock()
	q := a.queue
	a.queue = nil
	a.mu.Unlock()
	for _, f := range q {
		f()
	}
}

func (a *winApp) uiThread() {
	runtime.LockOSThread()
	defer close(a.done)
	// WebView2 must live in a single-threaded COM apartment.
	if hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded); int32(uint32(hr)) < 0 {
		a.log.Warn("CoInitializeEx failed", "hr", fmt.Sprintf("%08X", uint32(hr)))
	} else {
		defer procCoUninitialize.Call()
	}

	h, _, _ := procGetModuleHandleW.Call(0)
	a.hinst = h
	wndProc := syscall.NewCallback(windowProc)
	icon, _, _ := procLoadImageW.Call(h, 1, 1 /*IMAGE_ICON*/, 0, 0, 0x0040 /*LR_DEFAULTSIZE*/ |0x8000 /*LR_SHARED*/)
	smX, _, _ := procGetSystemMetrics.Call(49) // SM_CXSMICON
	smY, _, _ := procGetSystemMetrics.Call(50)
	iconSm, _, _ := procLoadImageW.Call(h, 1, 1, smX, smY, 0x8000)
	for _, c := range []struct {
		name  string
		style uint32
	}{{"SyncPodsDispatch", 0}, {"SyncPodsWindow", 0x0003 /*CS_HREDRAW|CS_VREDRAW*/}, {"SyncPodsPopup", csDropShadow}} {
		name, _ := windows.UTF16PtrFromString(c.name)
		wc := wndClassEx{
			Size: uint32(unsafe.Sizeof(wndClassEx{})), Style: c.style, WndProc: wndProc,
			Instance: windows.Handle(h), Icon: windows.Handle(icon), IconSm: windows.Handle(iconSm), ClassName: name,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	}
	cls, _ := windows.UTF16PtrFromString("SyncPodsDispatch")
	a.dispatch, _, _ = procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, h, 0)

	a.theme = a.systemTheme()
	tray.Register(a.eng, a, assets.TrayICO)
	close(a.ready)

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func windowProc(hwnd, message, wp, lp uintptr) uintptr {
	a := theApp
	if a != nil && hwnd == a.dispatch && message == wmRun {
		a.runQueue()
		return 0
	}
	if a != nil {
		if w := a.windows[hwnd]; w != nil {
			if r, handled := a.handle(w, message, wp, lp); handled {
				return r
			}
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wp, lp)
	return r
}

func (a *winApp) handle(w *webWindow, message, wp, lp uintptr) (uintptr, bool) {
	switch message {
	case wmSize:
		if w.web != nil {
			w.web.Resize()
		}
	case wmMove, wmMoving:
		if w.web != nil {
			_ = w.web.NotifyParentWindowPositionChanged()
		}
	case wmActivate:
		if wp&0xFFFF != 0 && w.web != nil {
			w.web.Focus()
		}
	case wmGetMinMaxInfo:
		if w.kind == "main" {
			scale := dpiOf(w.hwnd)
			mmi := *(**[10]int32)(unsafe.Pointer(&lp))          // lp points to a MINMAXINFO
			mmi[6], mmi[7] = int32(400*scale), int32(520*scale) // ptMinTrackSize
		}
		return 0, true
	case wmDpiChanged:
		r := *(**rect)(unsafe.Pointer(&lp)) // lp points to the suggested RECT
		procSetWindowPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
		return 0, true
	case wmClose:
		a.closeWindow(w)
		return 0, true
	case wmDestroy:
		a.log.Debug("window destroyed", "kind", w.kind)
		delete(a.windows, w.hwnd)
		if a.main == w {
			a.main = nil
		}
		if a.popup == w {
			a.popup = nil
		}
		return 0, true
	}
	return 0, false
}

func dpiOf(hwnd uintptr) float64 {
	if procGetDpiForWindow.Find() == nil && hwnd != 0 {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d > 0 {
			return float64(d) / 96
		}
	}
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d > 0 {
			return float64(d) / 96
		}
	}
	return 1
}

func workArea() rect {
	var r rect
	procSystemParametersInfo.Call(spiWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	return r
}

// systemTheme reads the Windows app theme ("light" or "dark").
func (a *winApp) systemTheme() string {
	if t := a.eng.Settings().Theme; t == "light" || t == "dark" {
		return t
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("AppsUseLightTheme"); err == nil && v == 0 {
			return "dark"
		}
	}
	return "light"
}

func setDarkTitle(hwnd uintptr, dark bool) {
	v := int32(0)
	if dark {
		v = 1
	}
	procDwmSetWindowAttr.Call(hwnd, 20 /*DWMWA_USE_IMMERSIVE_DARK_MODE*/, uintptr(unsafe.Pointer(&v)), 4)
}

const bridgeJS = `window.spSetTheme = (t) => window.chrome.webview.postMessage('theme:' + t);
window.spClose = () => window.chrome.webview.postMessage('close');
window.spResize = (h) => window.chrome.webview.postMessage('size:' + Math.ceil(h));`

// open creates a WebView2 window. Must run on the UI thread.
func (a *winApp) open(kind, url string) *webWindow {
	a.log.Debug("opening window", "kind", kind)
	scale := dpiOf(0)
	wa := workArea()
	var style, exStyle uintptr
	var x, y, w, h int32
	class := "SyncPodsWindow"
	if kind == "main" {
		style = wsOverlappedWindow | wsClipChildren
		w, h = int32(1080*scale), int32(760*scale)
		if aw := wa.Right - wa.Left; w > aw-40 {
			w = aw - 40
		}
		if ah := wa.Bottom - wa.Top; h > ah-40 {
			h = ah - 40
		}
		x, y = wa.Left+(wa.Right-wa.Left-w)/2, wa.Top+(wa.Bottom-wa.Top-h)/2
	} else {
		class = "SyncPodsPopup"
		style = wsPopup | wsClipChildren
		exStyle = wsExToolWindow | wsExTopmost
		w, h = int32(360*scale), int32(popupHeight*scale)
		x, y = wa.Right-w-int32(16*scale), wa.Bottom-h-int32(16*scale)
	}
	cls, _ := windows.UTF16PtrFromString(class)
	title, _ := windows.UTF16PtrFromString("SyncPods")
	hwnd, _, _ := procCreateWindowExW.Call(exStyle, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, a.hinst, 0)
	if hwnd == 0 {
		return nil
	}
	dark := a.theme == "dark"
	setDarkTitle(hwnd, dark)
	if kind == "popup" {
		pref := int32(2) // DWMWCP_ROUND
		procDwmSetWindowAttr.Call(hwnd, 33 /*DWMWA_WINDOW_CORNER_PREFERENCE*/, uintptr(unsafe.Pointer(&pref)), 4)
	}

	ww := &webWindow{kind: kind, hwnd: hwnd}
	a.windows[hwnd] = ww
	defer a.post(func() {}) // run whatever was queued meanwhile
	dataPath := filepath.Join(win.DataDir(), "WebView2")
	release, ready := a.webviewReady(dataPath)
	if !ready {
		delete(a.windows, hwnd)
		procDestroyWindow.Call(hwnd)
		a.webOK.Store(false)
		return nil
	}
	web := edge.NewChromium()
	web.DataPath = dataPath
	web.MessageCallback = func(m string) { a.onMessage(ww, m) }
	a.embedding = true
	ok := web.Embed(hwnd)
	a.embedding = false
	release()
	a.log.Debug("WebView2 embedded", "kind", kind, "ok", ok)
	if !ok {
		a.log.Error("WebView2 embedding failed")
		delete(a.windows, hwnd)
		procDestroyWindow.Call(hwnd)
		a.webOK.Store(false)
		return nil
	}
	ww.web = web
	if c2 := web.GetController().GetICoreWebView2Controller2(); c2 != nil {
		bg := edge.COREWEBVIEW2_COLOR{A: 255, R: 0xf5, G: 0xf5, B: 0xf7}
		switch {
		case dark && kind == "popup":
			bg = edge.COREWEBVIEW2_COLOR{A: 255, R: 0x1c, G: 0x1c, B: 0x1e}
		case dark:
			bg = edge.COREWEBVIEW2_COLOR{A: 255, R: 0x11, G: 0x11, B: 0x13}
		case kind == "popup":
			bg = edge.COREWEBVIEW2_COLOR{A: 255, R: 0xff, G: 0xff, B: 0xff}
		}
		_ = c2.PutDefaultBackgroundColor(bg)
		comCall(unsafe.Pointer(c2), 2) // Release the QueryInterface reference
	}
	if s, err := web.GetSettings(); err == nil {
		_ = s.PutAreDefaultContextMenusEnabled(a.opt.debug)
		_ = s.PutAreDevToolsEnabled(a.opt.debug)
		_ = s.PutIsStatusBarEnabled(false)
		_ = s.PutIsZoomControlEnabled(false)
		_ = s.PutAreBrowserAcceleratorKeysEnabled(a.opt.debug)
	}
	web.Init(bridgeJS)
	web.Resize()
	web.Navigate(url)
	if kind == "main" {
		procShowWindow.Call(hwnd, swShowNormal)
		procSetForegroundWindow.Call(hwnd)
	} else {
		procShowWindow.Call(hwnd, swShowNoActivate)
	}
	// The controller was created while its window was still hidden (to
	// avoid an empty flash). WebView2 then keeps its own child window hidden
	// until its visibility changes, so toggle it now that the window shows.
	_ = web.Hide()
	_ = web.Show()
	return ww
}

// closeWindow closes the WebView2 controller and destroys the window, so
// the browser processes exit while SyncPods sits in the tray.
func (a *winApp) closeWindow(w *webWindow) {
	a.log.Debug("closing window", "kind", w.kind)
	if w.web != nil {
		if c := w.web.GetController(); c != nil {
			comCall(unsafe.Pointer(c), 24) // ICoreWebView2Controller::Close
			comCall(unsafe.Pointer(c), 2)  // Release
		}
		w.web = nil
	}
	procDestroyWindow.Call(w.hwnd)
}

func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(table, index*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func (a *winApp) onMessage(w *webWindow, m string) {
	switch {
	case m == "close":
		a.post(func() {
			if a.windows[w.hwnd] == w {
				a.closeWindow(w)
			}
		})
	case m == "theme:dark" || m == "theme:light":
		a.theme = m[len("theme:"):]
		for _, ww := range a.windows {
			setDarkTitle(ww.hwnd, a.theme == "dark")
		}
	case strings.HasPrefix(m, "size:") && w.kind == "popup":
		if n, err := strconv.Atoi(m[len("size:"):]); err == nil {
			a.post(func() { a.fitPopup(w, n) })
		}
	}
}

// popupHeight is the initial pop-up height in CSS pixels; the page then
// reports the height its content needs.
const popupHeight = 392

// fitPopup gives the pop-up the height its content needs, keeping it above
// the taskbar.
func (a *winApp) fitPopup(w *webWindow, cssHeight int) {
	if a.windows[w.hwnd] != w {
		return
	}
	scale := dpiOf(w.hwnd)
	h := int32(float64(min(max(cssHeight, 240), 640)) * scale)
	var r rect
	procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	if d := h - (r.Bottom - r.Top); d >= -1 && d <= 1 {
		return
	}
	y := workArea().Bottom - h - int32(16*scale)
	procSetWindowPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(y), uintptr(r.Right-r.Left), uintptr(h), swpNoZOrder|swpNoActivate)
}

// ---------------------------------------------------------------------------
// core.UIHooks and tray.Actions

func (a *winApp) ShowMain() { a.ShowPage("") }

func (a *winApp) ShowPage(page string) {
	hash := ""
	if page != "" {
		hash = "#/" + page
	}
	url := a.srv.PageURL("/") + hash
	if !a.webOK.Load() {
		openInBrowser(a.srv.LaunchURL("/") + hash)
		return
	}
	a.post(func() {
		if a.quitting {
			return
		}
		if m := a.main; m != nil {
			if r, _, _ := procIsIconic.Call(m.hwnd); r != 0 {
				procShowWindow.Call(m.hwnd, swRestore)
			} else {
				procShowWindow.Call(m.hwnd, swShowNormal)
			}
			procSetForegroundWindow.Call(m.hwnd)
			if page != "" && m.web != nil {
				m.web.Eval("location.hash = '#/" + page + "'")
			}
			return
		}
		if a.main = a.open("main", url); a.main == nil {
			openInBrowser(a.srv.LaunchURL("/") + hash)
		}
	})
}

func (a *winApp) SupportsPopup() bool { return a.webOK.Load() }

func (a *winApp) ShowPopup(info core.PopupInfo) bool {
	if !a.webOK.Load() {
		return false
	}
	a.post(func() {
		if a.quitting {
			return
		}
		if p := a.popup; p != nil && p.web != nil {
			a.log.Debug("refreshing the open pop-up")
			p.web.Eval("window.spRefresh && window.spRefresh()")
			procShowWindow.Call(p.hwnd, swShowNoActivate)
			return
		}
		if a.popup = a.open("popup", a.srv.PageURL("/popup")); a.popup == nil {
			go a.eng.NotifyPopup(info)
		}
	})
	return true
}

func (a *winApp) Quit() {
	a.post(func() {
		if a.quitting {
			return
		}
		a.quitting = true
		for _, w := range a.windows {
			a.closeWindow(w)
		}
		tray.Quit()
		procPostQuitMessage.Call(0)
	})
}

// openInBrowser is the fallback when WebView2 is missing: Edge in app mode
// (installed on every Windows 10/11), otherwise the default browser.
func openInBrowser(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	edgeExe, _ := windows.UTF16PtrFromString("msedge.exe")
	args, _ := windows.UTF16PtrFromString("--app=" + url)
	if windows.ShellExecute(0, verb, edgeExe, args, nil, windows.SW_SHOWNORMAL) == nil {
		return
	}
	file, _ := windows.UTF16PtrFromString(url)
	_ = windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
