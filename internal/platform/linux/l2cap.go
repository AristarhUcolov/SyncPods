//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

const (
	btSecurity       = 4 // BT_SECURITY socket option (SOL_BLUETOOTH)
	btSecurityMedium = 2 // authenticated link: AirPods are paired anyway
)

// l2capConn is a connected L2CAP SOCK_SEQPACKET socket: every read returns
// exactly one packet. It runs on the Go runtime poller, so Close unblocks a
// pending ReadPacket. No root is needed.
type l2capConn struct {
	f   *os.File
	rmu sync.Mutex
	buf []byte
}

// dialL2CAP connects to psm on a Bluetooth Classic device.
func dialL2CAP(ctx context.Context, address string, psm uint16, timeout time.Duration) (*l2capConn, error) {
	addr, err := parseBDAddr(address)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_SEQPACKET|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, unix.BTPROTO_L2CAP)
	if err != nil {
		if errors.Is(err, unix.EAFNOSUPPORT) || errors.Is(err, unix.EPROTONOSUPPORT) ||
			errors.Is(err, unix.EPERM) || errors.Is(err, unix.EACCES) {
			// A kernel without Bluetooth sockets, or a sandbox (Flatpak
			// needs --allow=bluetooth).
			return nil, fmt.Errorf("%w: Bluetooth sockets are not available (%v)", platform.ErrNotSupported, err)
		}
		return nil, fmt.Errorf("l2cap socket: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			unix.Close(fd)
		}
	}()
	_ = unix.SetsockoptString(fd, unix.SOL_BLUETOOTH, btSecurity, string([]byte{btSecurityMedium, 0}))

	err = unix.Connect(fd, &unix.SockaddrL2{PSM: psm, Addr: addr, AddrType: unix.BDADDR_BREDR})
	switch {
	case err == nil:
	case errors.Is(err, unix.EINPROGRESS), errors.Is(err, unix.EAGAIN):
		if err := waitConnected(ctx, fd, timeout); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("l2cap connect: %w", err)
	}

	f := os.NewFile(uintptr(fd), "l2cap:"+address)
	if f == nil {
		return nil, errors.New("l2cap: bad descriptor")
	}
	keep = true
	return &l2capConn{f: f, buf: make([]byte, 4096)}, nil
}

// waitConnected waits for a non-blocking connect to finish.
func waitConnected(ctx context.Context, fd int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return errors.New("l2cap connect: timed out")
		}
		pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}
		n, err := unix.Poll(pfd, 200)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return fmt.Errorf("l2cap poll: %w", err)
		}
		if n == 0 || pfd[0].Revents == 0 {
			continue
		}
		soErr, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ERROR)
		if err != nil {
			return fmt.Errorf("l2cap connect: %w", err)
		}
		if soErr != 0 {
			return fmt.Errorf("l2cap connect: %w", unix.Errno(soErr))
		}
		if pfd[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
			return errors.New("l2cap connect: closed by the device")
		}
		return nil
	}
}

func (c *l2capConn) ReadPacket() ([]byte, error) {
	c.rmu.Lock()
	defer c.rmu.Unlock()
	n, err := c.f.Read(c.buf)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), c.buf[:n]...), nil
}

func (c *l2capConn) WritePacket(p []byte) error {
	_, err := c.f.Write(p)
	return err
}

func (c *l2capConn) Close() error { return c.f.Close() }
