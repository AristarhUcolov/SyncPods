// Package att is a small client for the Bluetooth Attribute Protocol, run
// over the L2CAP channel AirPods open on PSM 31 next to AAP. AirPods keep a
// few settings there that AAP doesn't carry: Transparency customization
// (amplification, balance, tone, ambient noise reduction, Conversation
// Boost), the hearing aid's audiogram and adjustments, and Loud Sound
// Reduction.
//
// AirPods answer only hosts that present Apple's Device ID (vendor 0x004C).
// The value layouts come from LibrePods' research; SyncPods implements them
// from scratch.
package att

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

// PSM is the L2CAP PSM of ATT over Bluetooth Classic.
const PSM = 0x1F

// Handles of the AirPods attributes SyncPods uses. Each value's Client
// Characteristic Configuration descriptor is the next handle.
const (
	HandleTransparency       uint16 = 0x18
	HandleLoudSoundReduction uint16 = 0x1B // notifications don't work on it
	HandleHearingAid         uint16 = 0x2A
)

// Attribute Protocol opcodes.
const (
	opError            = 0x01
	opExchangeMTU      = 0x02
	opFindInfo         = 0x04
	opFindByTypeValue  = 0x06
	opReadByType       = 0x08
	opReadReq          = 0x0A
	opReadResp         = 0x0B
	opReadBlob         = 0x0C
	opReadMultiple     = 0x0E
	opReadByGroupType  = 0x10
	opWriteReq         = 0x12
	opWriteResp        = 0x13
	opPrepareWrite     = 0x16
	opExecuteWrite     = 0x18
	opNotification     = 0x1B
	opIndication       = 0x1D
	opConfirmation     = 0x1E
	errRequestNotSupp  = 0x06
	errAttrNotFound    = 0x0A
	defaultTimeout     = 3 * time.Second
	notificationsOnCCC = 0x01
)

// Transport is a connected L2CAP channel: one ATT PDU per packet.
type Transport interface {
	ReadPacket() ([]byte, error)
	WritePacket(p []byte) error
	Close() error
}

// Error is an ATT Error Response from the AirPods.
type Error struct {
	Request byte
	Handle  uint16
	Code    byte
}

func (e *Error) Error() string {
	return fmt.Sprintf("att: request %#02x on handle %#04x failed with code %#02x", e.Request, e.Handle, e.Code)
}

// ErrClosed is returned once the channel has closed.
var ErrClosed = errors.New("att: channel closed")

// Client runs requests one at a time and reports notifications.
type Client struct {
	t        Transport
	notify   func(handle uint16, value []byte)
	reqMu    sync.Mutex  // one outstanding request, as ATT requires
	resp     chan []byte // responses and error responses
	done     chan struct{}
	closeErr error
	once     sync.Once
}

// NewClient wraps t; notify (may be nil) receives notifications and
// indications on the reader goroutine. Call Run to start reading.
func NewClient(t Transport, notify func(handle uint16, value []byte)) *Client {
	return &Client{t: t, notify: notify, resp: make(chan []byte, 1), done: make(chan struct{})}
}

// Run reads PDUs until the channel fails or Close is called.
func (c *Client) Run() error {
	for {
		p, err := c.t.ReadPacket()
		if err != nil {
			c.shutdown(err)
			return err
		}
		if len(p) == 0 {
			continue
		}
		switch op := p[0]; op {
		case opReadResp, opWriteResp, opError:
			select {
			case c.resp <- p:
			default: // nobody waits (a late answer after a timeout)
			}
		case opNotification, opIndication:
			if op == opIndication {
				_ = c.t.WritePacket([]byte{opConfirmation})
			}
			if len(p) >= 3 && c.notify != nil {
				c.notify(binary.LittleEndian.Uint16(p[1:3]), append([]byte(nil), p[3:]...))
			}
		default:
			c.refuse(p)
		}
	}
}

// refuse answers requests from the AirPods (SyncPods has no attributes of
// its own), so they don't wait for a reply that never comes.
func (c *Client) refuse(p []byte) {
	var code byte
	switch p[0] {
	case opFindInfo, opFindByTypeValue, opReadByType, opReadByGroupType:
		code = errAttrNotFound
	case opExchangeMTU, opReadReq, opReadBlob, opReadMultiple, opWriteReq, opPrepareWrite, opExecuteWrite:
		code = errRequestNotSupp
	default:
		return // commands and responses need no answer
	}
	var handle uint16
	if len(p) >= 3 && p[0] != opExchangeMTU && p[0] != opExecuteWrite {
		handle = binary.LittleEndian.Uint16(p[1:3])
	}
	_ = c.t.WritePacket([]byte{opError, p[0], byte(handle), byte(handle >> 8), code})
}

func (c *Client) shutdown(err error) {
	c.once.Do(func() {
		c.closeErr = err
		close(c.done)
	})
}

// Close closes the channel; Run returns.
func (c *Client) Close() error {
	c.shutdown(ErrClosed)
	return c.t.Close()
}

// Done is closed when the channel ends.
func (c *Client) Done() <-chan struct{} { return c.done }

// Read returns the value of an attribute.
func (c *Client) Read(ctx context.Context, handle uint16) ([]byte, error) {
	p, err := c.request(ctx, []byte{opReadReq, byte(handle), byte(handle >> 8)}, opReadResp)
	if err != nil {
		return nil, err
	}
	return p[1:], nil
}

// Write sets the value of an attribute and waits for the confirmation.
func (c *Client) Write(ctx context.Context, handle uint16, value []byte) error {
	pdu := append([]byte{opWriteReq, byte(handle), byte(handle >> 8)}, value...)
	_, err := c.request(ctx, pdu, opWriteResp)
	return err
}

// Subscribe turns on notifications for an attribute through its Client
// Characteristic Configuration descriptor (handle + 1). AirPods accept the
// single byte LibrePods sends.
func (c *Client) Subscribe(ctx context.Context, handle uint16) error {
	return c.Write(ctx, handle+1, []byte{notificationsOnCCC})
}

func (c *Client) request(ctx context.Context, pdu []byte, want byte) ([]byte, error) {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()
	select {
	case <-c.resp: // drop a stale answer
	default:
	}
	if err := c.t.WritePacket(pdu); err != nil {
		return nil, err
	}
	timer := time.NewTimer(defaultTimeout)
	defer timer.Stop()
	for {
		select {
		case p := <-c.resp:
			if p[0] == opError {
				if len(p) < 5 || p[1] != pdu[0] {
					continue // an error for an older request
				}
				return nil, &Error{Request: p[1], Handle: binary.LittleEndian.Uint16(p[2:4]), Code: p[4]}
			}
			if p[0] != want {
				continue
			}
			return p, nil
		case <-timer.C:
			return nil, fmt.Errorf("att: no answer to request %#02x", pdu[0])
		case <-c.done:
			return nil, c.closeErr
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
