package ble

import (
	"crypto/aes"
	"fmt"
	"strconv"
	"strings"
)

// Address is a Bluetooth device address in display order (most significant
// byte first), i.e. "AA:BB:CC:DD:EE:FF" -> {0xAA, 0xBB, ...}.
type Address [6]byte

// ParseAddress parses "AA:BB:CC:DD:EE:FF" (also accepts '-' or '_').
func ParseAddress(s string) (Address, error) {
	var a Address
	s = strings.NewReplacer("-", ":", "_", ":").Replace(strings.TrimSpace(s))
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		return a, fmt.Errorf("ble: bad address %q", s)
	}
	for i, p := range parts {
		v, err := strconv.ParseUint(p, 16, 8)
		if err != nil {
			return a, fmt.Errorf("ble: bad address %q", s)
		}
		a[i] = byte(v)
	}
	return a, nil
}

// String formats the address as "AA:BB:CC:DD:EE:FF".
func (a Address) String() string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", a[0], a[1], a[2], a[3], a[4], a[5])
}

// IsResolvable reports whether the address is a resolvable private address
// (the two most significant bits are 0b01).
func (a Address) IsResolvable() bool { return a[0]>>6 == 0x01 }

// ResolveRPA reports whether a resolvable private address was generated from
// the given Identity Resolving Key. AirPods rotate their BLE address every few
// minutes; with the IRK (obtained over the AAP connection) we can still tell
// "our" AirPods apart from somebody else's.
//
// Keys are transported little-endian by some stacks and big-endian by others,
// so both byte orders are tried. A false positive requires a 24-bit hash
// collision, which is negligible.
func ResolveRPA(irk []byte, addr Address) bool {
	if len(irk) != 16 || !addr.IsResolvable() {
		return false
	}
	if ah(irk, addr) {
		return true
	}
	rev := make([]byte, 16)
	for i := range irk {
		rev[15-i] = irk[i]
	}
	return ah(rev, addr)
}

// ah implements the random address hash function from the Bluetooth Core
// specification (Vol 3, Part H, 2.2.2): ah(k, r) = e(k, padding || r) mod 2^24.
func ah(key []byte, addr Address) bool {
	block, err := aes.NewCipher(key)
	if err != nil {
		return false
	}
	var in, out [16]byte
	copy(in[13:], addr[0:3]) // prand, most significant byte first
	block.Encrypt(out[:], in[:])
	return out[13] == addr[3] && out[14] == addr[4] && out[15] == addr[5]
}
