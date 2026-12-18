//go:build windows

package win

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Core Audio through raw COM calls on a dedicated thread.

var (
	clsidMMDeviceEnumerator   = ole.NewGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnumerator    = ole.NewGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidIAudioEndpointVolume   = ole.NewGUID("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	iidIAudioMeterInformation = ole.NewGUID("{C02216F6-8C67-4B5B-9D00-D008E73E0064}")
)

// Float arguments are passed in XMM registers on amd64; Go's syscall layer
// copies the integer argument registers into XMM0-3, and 386 passes floats
// on the stack, so both work. Other architectures are not supported.
var floatArgsSupported = runtime.GOARCH == "amd64" || runtime.GOARCH == "386"

const (
	eRender      = 0
	eMultimedia  = 1
	clsctxAll    = 0x17
	vtRelease    = 2
	vtGetDefault = 4 // IMMDeviceEnumerator::GetDefaultAudioEndpoint
	vtActivate   = 3 // IMMDevice::Activate
	vtPeak       = 3 // IAudioMeterInformation::GetPeakValue
	vtChannels   = 5 // IAudioEndpointVolume::GetChannelCount
	vtSetMaster  = 7 // SetMasterVolumeLevelScalar
	vtGetMaster  = 9 // GetMasterVolumeLevelScalar
	vtSetChannel = 11
	vtGetChannel = 13
)

func vtbl(obj unsafe.Pointer, i int) uintptr {
	table := *(*unsafe.Pointer)(obj)
	return *(*uintptr)(unsafe.Add(table, i*int(unsafe.Sizeof(uintptr(0)))))
}

func comCall(obj unsafe.Pointer, i int, args ...uintptr) error {
	all := append([]uintptr{uintptr(obj)}, args...)
	hr, _, _ := syscall.SyscallN(vtbl(obj, i), all...)
	if int32(hr) < 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(hr))
	}
	return nil
}

func release(obj unsafe.Pointer) {
	if obj != nil {
		_ = comCall(obj, vtRelease)
	}
}

type audioService struct {
	log   *slog.Logger
	once  sync.Once
	calls chan func()
	err   error
}

func newAudioService(log *slog.Logger) *audioService {
	return &audioService{log: log, calls: make(chan func())}
}

func (a *audioService) start() {
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
			var oe *ole.OleError
			if !errors.As(err, &oe) || oe.Code() != 1 { // S_FALSE: already initialized
				a.err = err
			}
		}
		close(ready)
		for f := range a.calls {
			f()
		}
	}()
	<-ready
}

// do runs f on the COM thread.
func (a *audioService) do(f func() error) error {
	a.once.Do(a.start)
	if a.err != nil {
		return a.err
	}
	done := make(chan error, 1)
	a.calls <- func() { done <- f() }
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("audio call timed out")
	}
}

// activate returns an interface of the default render endpoint. Must run on
// the COM thread.
func activate(iid *ole.GUID) (unsafe.Pointer, error) {
	unk, err := ole.CreateInstance(clsidMMDeviceEnumerator, iidIMMDeviceEnumerator)
	if err != nil {
		return nil, err
	}
	enum := unsafe.Pointer(unk)
	defer release(enum)
	var dev unsafe.Pointer
	if err := comCall(enum, vtGetDefault, eRender, eMultimedia, uintptr(unsafe.Pointer(&dev))); err != nil {
		return nil, fmt.Errorf("no default output: %w", err)
	}
	defer release(dev)
	var out unsafe.Pointer
	if err := comCall(dev, vtActivate, uintptr(unsafe.Pointer(iid)), clsctxAll, 0, uintptr(unsafe.Pointer(&out))); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *audioService) withVolume(f func(ev unsafe.Pointer) error) error {
	return a.do(func() error {
		ev, err := activate(iidIAudioEndpointVolume)
		if err != nil {
			return err
		}
		defer release(ev)
		return f(ev)
	})
}

// Volume returns the master volume (0..1).
func (a *audioService) Volume() (float64, error) {
	var v float32
	err := a.withVolume(func(ev unsafe.Pointer) error {
		return comCall(ev, vtGetMaster, uintptr(unsafe.Pointer(&v)))
	})
	return float64(v), err
}

// SetVolume sets the master volume (0..1).
func (a *audioService) SetVolume(v float64) error {
	if !floatArgsSupported {
		return platform.ErrNotSupported
	}
	v = math.Max(0, math.Min(1, v))
	return a.withVolume(func(ev unsafe.Pointer) error {
		return comCall(ev, vtSetMaster, uintptr(math.Float32bits(float32(v))), 0)
	})
}

func channelLevels(ev unsafe.Pointer) (l, r float32, err error) {
	var n uint32
	if err = comCall(ev, vtChannels, uintptr(unsafe.Pointer(&n))); err != nil {
		return
	}
	if n < 2 {
		return 0, 0, platform.ErrNotSupported
	}
	if err = comCall(ev, vtGetChannel, 0, uintptr(unsafe.Pointer(&l))); err != nil {
		return
	}
	err = comCall(ev, vtGetChannel, 1, uintptr(unsafe.Pointer(&r)))
	return
}

// Balance returns -1 (left) .. +1 (right).
func (a *audioService) Balance() (float64, error) {
	var bal float64
	err := a.withVolume(func(ev unsafe.Pointer) error {
		l, r, err := channelLevels(ev)
		if err != nil {
			return err
		}
		bal = balanceFromLevels(float64(l), float64(r))
		return nil
	})
	return bal, err
}

// SetBalance keeps the louder channel and attenuates the other one.
func (a *audioService) SetBalance(b float64) error {
	if !floatArgsSupported {
		return platform.ErrNotSupported
	}
	b = math.Max(-1, math.Min(1, b))
	return a.withVolume(func(ev unsafe.Pointer) error {
		l, r, err := channelLevels(ev)
		if err != nil {
			return err
		}
		nl, nr := levelsFromBalance(math.Max(float64(l), float64(r)), b)
		if err := comCall(ev, vtSetChannel, 0, uintptr(math.Float32bits(float32(nl))), 0); err != nil {
			return err
		}
		return comCall(ev, vtSetChannel, 1, uintptr(math.Float32bits(float32(nr))), 0)
	})
}

func balanceFromLevels(l, r float64) float64 {
	switch {
	case l <= 0 && r <= 0, math.Abs(l-r) < 0.005:
		return 0
	case r < l:
		return -(1 - r/l)
	default:
		return 1 - l/r
	}
}

func levelsFromBalance(master, b float64) (l, r float64) {
	l, r = master, master
	if b < 0 {
		r = master * (1 + b)
	} else if b > 0 {
		l = master * (1 - b)
	}
	return
}

// isPlaying samples the output peak meter: something is playing when any
// sample is above silence.
func (a *audioService) isPlaying() (bool, error) {
	playing := false
	err := a.do(func() error {
		m, err := activate(iidIAudioMeterInformation)
		if err != nil {
			return err
		}
		defer release(m)
		for i := 0; i < 6; i++ {
			var peak float32
			if err := comCall(m, vtPeak, uintptr(unsafe.Pointer(&peak))); err != nil {
				return err
			}
			if peak > 0.0005 {
				playing = true
				return nil
			}
			time.Sleep(50 * time.Millisecond)
		}
		return nil
	})
	return playing, err
}
