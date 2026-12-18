package core

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// Key codes carry the AirPods' broadcast keys to another SyncPods install,
// such as a Windows PC, which can't read them over the control channel:
//
//	SPK1-<Bluetooth address>-<IRK>[-<encryption key>]
//
// all in hex. The IRK recognises the AirPods' rotating BLE addresses; the
// encryption key reveals 1% battery levels in their broadcasts.
const keyCodePrefix = "SPK1"

// ErrKeyCode is returned for text that isn't a valid key code.
var ErrKeyCode = errors.New("not a SyncPods key code")

// Keys are the broadcast keys of one pair of AirPods.
type Keys struct {
	Address string // AA:BB:CC:DD:EE:FF
	IRK     []byte
	EncKey  []byte // nil when the AirPods didn't send one
}

// KeyCode returns the key code of the remembered AirPods, or "" when
// SyncPods has no IRK for them.
func (ld *LastDevice) KeyCode() string {
	if ld == nil {
		return ""
	}
	addr, err := hex.DecodeString(strings.ReplaceAll(ld.Address, ":", ""))
	irk, err2 := hex.DecodeString(ld.IRK)
	if err != nil || err2 != nil || len(addr) != 6 || len(irk) != 16 {
		return ""
	}
	code := keyCodePrefix + "-" + strings.ToUpper(hex.EncodeToString(addr)) + "-" + hex.EncodeToString(irk)
	if enc, err := hex.DecodeString(ld.EncKey); err == nil && len(enc) == 16 {
		code += "-" + hex.EncodeToString(enc)
	}
	return code
}

// ParseKeyCode reads a key code; spaces and letter case don't matter.
func ParseKeyCode(code string) (Keys, error) {
	code = strings.Join(strings.Fields(code), "")
	f := strings.Split(code, "-")
	if (len(f) != 3 && len(f) != 4) || !strings.EqualFold(f[0], keyCodePrefix) {
		return Keys{}, ErrKeyCode
	}
	part := func(s string, n int) ([]byte, error) {
		b, err := hex.DecodeString(s)
		if err != nil || len(b) != n {
			return nil, ErrKeyCode
		}
		return b, nil
	}
	addr, err := part(f[1], 6)
	if err != nil {
		return Keys{}, err
	}
	k := Keys{Address: platform.NormalizeAddress(fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
		addr[0], addr[1], addr[2], addr[3], addr[4], addr[5]))}
	if k.IRK, err = part(f[2], 16); err != nil {
		return Keys{}, err
	}
	if len(f) == 4 {
		if k.EncKey, err = part(f[3], 16); err != nil {
			return Keys{}, err
		}
	}
	return k, nil
}

// importKeys starts using keys from another install and remembers them.
func (e *Engine) importKeys(k Keys) error {
	e.mu.Lock()
	e.irk, e.encKey, e.irkAddr = k.IRK, k.EncKey, k.Address
	e.mu.Unlock()
	err := e.store.Update(func(s *Settings) {
		ld := &LastDevice{Address: k.Address}
		if s.LastDevice != nil && s.LastDevice.Address == k.Address {
			c := *s.LastDevice
			ld = &c
		}
		ld.IRK, ld.EncKey = hex.EncodeToString(k.IRK), ""
		if len(k.EncKey) == 16 {
			ld.EncKey = hex.EncodeToString(k.EncKey)
		}
		s.LastDevice = ld
	})
	e.log.Info("imported proximity keys", "address", k.Address, "exactBattery", k.EncKey != nil)
	e.changed()
	return err
}
