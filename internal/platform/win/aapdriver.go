//go:build windows

package win

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Windows does not let programs open L2CAP channels, so the AirPods control
// channel (AAP) goes through the SyncPods driver (driver/windows). These
// values mirror driver/windows/public.h.
var guidAAPDriver = windows.GUID{
	Data1: 0xa0d34640, Data2: 0xe062, Data3: 0x4c8a,
	Data4: [8]byte{0x92, 0x90, 0xc0, 0xa9, 0x8d, 0x45, 0x6e, 0x8e},
}

const (
	aapDriverVersion  = 1
	aapDriverChannel  = `\aap`
	ioctlAAPGetInfo   = 0x00222000 // CTL_CODE(FILE_DEVICE_UNKNOWN, 0x800, METHOD_BUFFERED, FILE_ANY_ACCESS)
	aapFlagOpen       = 0x1
	aapDriverService  = "SyncPodsAAP"
	aapDriverRegistry = `SYSTEM\CurrentControlSet\Services\` + aapDriverService

	// Device Manager's code 52: Windows cannot verify the driver's signature.
	cmProbUnsignedDriver = 52
)

// aapDriverInfo is SYNCPODS_AAP_INFO.
type aapDriverInfo struct {
	Version uint32
	Flags   uint32
	Address uint64
	PSM     uint16
	_       uint16
	InMTU   uint32
	OutMTU  uint32
	_       uint32
}

// aapDriverInstalled reports whether the driver is installed.
func aapDriverInstalled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, aapDriverRegistry, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// aapDriverState tells whether the control channel can be opened and, if
// not, why (Caps.AAPNote):
//
//	windows           the driver is not installed
//	windows-unsigned  Windows refused the driver's signature (test builds
//	                  load only in test mode)
//	windows-driver    Windows reports another problem with the driver
func aapDriverState(installed bool, nodes []aapNode) (bool, string) {
	if !installed {
		return false, "windows"
	}
	for _, n := range nodes {
		if !n.Present || n.Problem == 0 || !strings.EqualFold(n.Service, aapDriverService) {
			continue
		}
		if n.Problem == cmProbUnsignedDriver {
			return false, "windows-unsigned"
		}
		return false, "windows-driver"
	}
	return true, ""
}

// OpenAAP opens the AirPods control channel through the SyncPods driver.
func (b *Backend) OpenAAP(ctx context.Context, address string) (aap.Transport, error) {
	if !aapDriverInstalled() {
		return nil, platform.ErrNotSupported
	}
	path, err := aapDriverPath(platform.NormalizeAddress(address))
	if err != nil {
		return nil, err
	}
	return openAAPChannel(ctx, path)
}

// aapDriverPath finds the driver's device for the AirPods with this address.
func aapDriverPath(address string) (string, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &guidAAPDriver, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return "", fmt.Errorf("listing the SyncPods driver's devices: %w", err)
	}
	for _, p := range paths {
		info, err := queryAAPDriver(p)
		if err == nil && formatAddress(info.Address) == address {
			return p, nil
		}
	}
	for _, n := range aapNodes() {
		if n.Address != address {
			continue
		}
		switch {
		case !n.Present:
			return "", errors.New("Windows has not set these AirPods up yet")
		case n.Problem == cmProbUnsignedDriver:
			return "", errors.New("Windows refused the driver's signature (code 52)")
		case n.Problem != 0:
			return "", fmt.Errorf("the SyncPods driver did not start (Device Manager code %d)", n.Problem)
		}
		return "", errors.New("the SyncPods driver is not serving these AirPods yet")
	}
	return "", errors.New("Windows lists no control service for these headphones")
}

// queryAAPDriver asks a driver device which AirPods it belongs to.
func queryAAPDriver(path string) (aapDriverInfo, error) {
	var info aapDriverInfo
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return info, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return info, err
	}
	defer windows.CloseHandle(h)
	// A synchronous handle: info stays put until the call returns.
	var n uint32
	err = windows.DeviceIoControl(h, ioctlAAPGetInfo, nil, 0,
		(*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), &n, nil)
	if err != nil {
		return info, err
	}
	if n < uint32(unsafe.Sizeof(info)) || info.Version != aapDriverVersion {
		return info, fmt.Errorf("the SyncPods driver speaks version %d, this app needs %d", info.Version, aapDriverVersion)
	}
	return info, nil
}

// openAAPChannel opens the channel; the driver completes the open once the
// AirPods accepted it (or refused).
func openAAPChannel(ctx context.Context, path string) (aap.Transport, error) {
	name, err := windows.UTF16PtrFromString(path + aapDriverChannel)
	if err != nil {
		return nil, err
	}
	type result struct {
		h   windows.Handle
		err error
	}
	done := make(chan result, 1)
	go func() {
		h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED, 0)
		done <- result{h, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, fmt.Errorf("opening the control channel: %w", r.err)
		}
		return newDriverConn(r.h)
	case <-ctx.Done():
		go func() {
			if r := <-done; r.err == nil {
				windows.CloseHandle(r.h)
			}
		}()
		return nil, ctx.Err()
	}
}

// driverConn is an open channel. Reads and writes run at the same time, so
// the handle is overlapped; every buffer the driver fills or reads lives in
// this heap object until its operation has finished.
type driverConn struct {
	h     windows.Handle
	info  aapDriverInfo
	read  driverOp
	write driverOp

	rmu sync.Mutex // one read at a time
	wmu sync.Mutex // one write at a time

	mu     sync.Mutex // guards closed; operations start under it
	closed bool
	busy   sync.WaitGroup
}

type driverOp struct {
	ov  windows.Overlapped
	buf []byte
}

var errDriverConnClosed = errors.New("the control channel is closed")

func newDriverConn(h windows.Handle) (*driverConn, error) {
	c := &driverConn{h: h}
	for _, op := range []*driverOp{&c.read, &c.write} {
		ev, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			c.release()
			return nil, err
		}
		op.ov.HEvent = ev
	}
	_, err := c.do(&c.read, func(ov *windows.Overlapped) error {
		return windows.DeviceIoControl(c.h, ioctlAAPGetInfo, nil, 0,
			(*byte)(unsafe.Pointer(&c.info)), uint32(unsafe.Sizeof(c.info)), nil, ov)
	})
	switch {
	case err != nil:
		c.release()
		return nil, fmt.Errorf("asking the SyncPods driver about the channel: %w", err)
	case c.info.Version != aapDriverVersion:
		c.release()
		return nil, fmt.Errorf("the SyncPods driver speaks version %d, this app needs %d", c.info.Version, aapDriverVersion)
	case c.info.Flags&aapFlagOpen == 0 || c.info.InMTU == 0 || c.info.OutMTU == 0:
		c.release()
		return nil, errors.New("the AirPods closed the control channel")
	}
	c.read.buf = make([]byte, c.info.InMTU)
	c.write.buf = make([]byte, c.info.OutMTU)
	return c, nil
}

// do starts one overlapped operation and waits for it. Starting happens
// under mu, so Close either sees the operation and cancels it, or the
// operation sees the closed connection and never starts.
func (c *driverConn) do(op *driverOp, start func(*windows.Overlapped) error) (int, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return 0, errDriverConnClosed
	}
	c.busy.Add(1)
	defer c.busy.Done()
	op.ov = windows.Overlapped{HEvent: op.ov.HEvent}
	err := start(&op.ov)
	c.mu.Unlock()
	if err != nil && err != windows.ERROR_IO_PENDING {
		return 0, err
	}
	var n uint32
	if err := windows.GetOverlappedResult(c.h, &op.ov, &n, true); err != nil {
		return 0, err
	}
	return int(n), nil
}

// ReadPacket returns the next packet from the AirPods.
func (c *driverConn) ReadPacket() ([]byte, error) {
	c.rmu.Lock()
	defer c.rmu.Unlock()
	n, err := c.do(&c.read, func(ov *windows.Overlapped) error {
		return windows.ReadFile(c.h, c.read.buf, nil, ov)
	})
	if err != nil {
		return nil, c.ioError(err)
	}
	return append([]byte(nil), c.read.buf[:n]...), nil
}

// WritePacket sends one packet.
func (c *driverConn) WritePacket(p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if len(p) > len(c.write.buf) {
		return fmt.Errorf("a %d-byte packet does not fit the channel (%d bytes)", len(p), len(c.write.buf))
	}
	n := copy(c.write.buf, p)
	_, err := c.do(&c.write, func(ov *windows.Overlapped) error {
		return windows.WriteFile(c.h, c.write.buf[:n], nil, ov)
	})
	return c.ioError(err)
}

// ioError turns the ends of a channel into io.EOF.
func (c *driverConn) ioError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errDriverConnClosed), errors.Is(err, windows.ERROR_BROKEN_PIPE):
		return io.EOF
	case errors.Is(err, windows.ERROR_OPERATION_ABORTED):
		c.mu.Lock()
		closed := c.closed
		c.mu.Unlock()
		if closed {
			return io.EOF
		}
	}
	return err
}

// Close cancels waiting reads and writes, then closes the channel.
func (c *driverConn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	windows.CancelIoEx(c.h, nil)
	c.busy.Wait()
	return c.release()
}

func (c *driverConn) release() error {
	for _, op := range []*driverOp{&c.read, &c.write} {
		if op.ov.HEvent != 0 {
			windows.CloseHandle(op.ov.HEvent)
			op.ov.HEvent = 0
		}
	}
	return windows.CloseHandle(c.h)
}
