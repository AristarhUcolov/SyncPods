package aap

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Transport is a packet-oriented connection to the AirPods (an L2CAP
// SOCK_SEQPACKET socket on Linux, a BluetoothSocket on Android, a simulated
// device in demo mode). Each ReadPacket call returns exactly one AAP packet.
type Transport interface {
	ReadPacket() ([]byte, error)
	WritePacket(p []byte) error
	Close() error
}

// Event is anything decoded from the AirPods.
type Event interface{ aapEvent() }

type (
	// ReadyEvent is emitted once the initialization sequence has been sent.
	ReadyEvent struct{}
	// BatteryEvent carries exact (1%) battery levels.
	BatteryEvent struct{ Entries []BatteryEntry }
	// EarEvent carries the primary/secondary pod positions.
	EarEvent struct{ Primary, Secondary EarState }
	// ControlEvent reports the current value of a setting.
	ControlEvent struct{ Value ControlValue }
	// InfoEvent carries name, model number, serials and firmware.
	InfoEvent struct{ Info DeviceInfo }
	// ConversationEvent reports a conversation awareness speech level.
	ConversationEvent struct{ Level byte }
	// HeadTrackingEvent carries one head orientation sample.
	HeadTrackingEvent struct{ Sample HeadTracking }
	// KeysEvent carries the BLE proximity keys.
	KeysEvent struct{ Keys ProximityKeys }
	// StemEvent reports a stem press forwarded to the host.
	StemEvent struct{ Press StemPress }
	// EQEvent reports the custom equalizer.
	EQEvent struct{ EQ CustomEQ }
	// UnknownEvent is a packet SyncPods does not decode (logged for research).
	UnknownEvent struct{ Packet Packet }
)

func (ReadyEvent) aapEvent()        {}
func (BatteryEvent) aapEvent()      {}
func (EarEvent) aapEvent()          {}
func (ControlEvent) aapEvent()      {}
func (InfoEvent) aapEvent()         {}
func (ConversationEvent) aapEvent() {}
func (HeadTrackingEvent) aapEvent() {}
func (KeysEvent) aapEvent()         {}
func (StemEvent) aapEvent()         {}
func (EQEvent) aapEvent()           {}
func (UnknownEvent) aapEvent()      {}

// Client drives one AAP session.
type Client struct {
	t   Transport
	log *slog.Logger

	wmu    sync.Mutex
	closed bool
}

// NewClient wraps a connected transport.
func NewClient(t Transport, log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{t: t, log: log}
}

// ErrClosed is returned by Send after the client has been closed.
var ErrClosed = errors.New("aap: client closed")

// Send writes one packet.
func (c *Client) Send(p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed {
		return ErrClosed
	}
	c.log.Debug("aap send", "hex", hex.EncodeToString(p))
	return c.t.WritePacket(p)
}

// Close closes the transport.
func (c *Client) Close() error {
	c.wmu.Lock()
	if c.closed {
		c.wmu.Unlock()
		return nil
	}
	c.closed = true
	c.wmu.Unlock()
	return c.t.Close()
}

// Run performs the handshake and then decodes packets, passing each event to
// handle, until the transport fails or ctx is cancelled. handle is called from
// the Run goroutine.
func (c *Client) Run(ctx context.Context, featureFlags byte, handle func(Event)) error {
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	defer c.Close()

	if err := c.Send(Handshake()); err != nil {
		return err
	}

	// The rest of the initialization is sent once the AirPods answer the
	// handshake (or after a short delay, for firmware that stays silent).
	var once sync.Once
	initialize := func() {
		once.Do(func() {
			for _, p := range [][]byte{SetFeatures(featureFlags), RequestNotifications(), RequestProximityKeys()} {
				if err := c.Send(p); err != nil {
					c.log.Warn("aap init send failed", "err", err)
					return
				}
				time.Sleep(30 * time.Millisecond)
			}
			handle(ReadyEvent{})
		})
	}
	timer := time.AfterFunc(500*time.Millisecond, initialize)
	defer timer.Stop()

	for {
		raw, err := c.t.ReadPacket()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if len(raw) == 0 {
			continue
		}
		timer.Stop()
		initialize()
		c.dispatch(raw, handle)
	}
}

func (c *Client) dispatch(raw []byte, handle func(Event)) {
	pkt, ok := Decode(raw)
	if !ok {
		c.log.Debug("aap recv (non-standard)", "hex", hex.EncodeToString(raw))
		return
	}
	switch pkt.Opcode {
	case OpBattery:
		if entries, err := ParseBattery(pkt.Payload); err == nil {
			handle(BatteryEvent{Entries: entries})
			return
		}
	case OpEarDetection:
		if p, s, err := ParseEarDetection(pkt.Payload); err == nil {
			handle(EarEvent{Primary: p, Secondary: s})
			return
		}
	case OpControl:
		if v, err := ParseControl(pkt.Payload); err == nil {
			handle(ControlEvent{Value: v})
			return
		}
	case OpDeviceInfo:
		handle(InfoEvent{Info: ParseDeviceInfo(pkt.Payload)})
		return
	case OpConversation:
		if lvl, err := ParseConversation(pkt.Payload); err == nil {
			handle(ConversationEvent{Level: lvl})
			return
		}
	case OpHeadTracking:
		if s, ok := ParseHeadTracking(raw); ok {
			handle(HeadTrackingEvent{Sample: s})
			return
		}
	case OpProximityKeysResp:
		if k, err := ParseProximityKeys(pkt.Payload); err == nil {
			handle(KeysEvent{Keys: k})
			return
		}
	case OpStemPress:
		if p, err := ParseStemPress(pkt.Payload); err == nil {
			handle(StemEvent{Press: p})
			return
		}
	case OpCustomEQ:
		if eq, err := ParseCustomEQ(pkt.Payload); err == nil {
			handle(EQEvent{EQ: eq})
			return
		}
	}
	c.log.Debug("aap recv", "op", pkt.Opcode.String(), "hex", hex.EncodeToString(raw))
	handle(UnknownEvent{Packet: pkt})
}
