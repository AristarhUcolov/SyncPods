package ble

import "crypto/aes"

// Exact holds the 1% battery levels hidden in the encrypted part of a
// proximity message. Unknown levels are -1.
type Exact struct {
	Left  Pod
	Right Pod
	Case  Pod
}

// Decrypt reads the exact battery levels from the encrypted payload with the
// AirPods' encryption key (sent with the IRK over the control channel). The
// payload is one AES-128 block; once decrypted, bytes 1 and 2 hold the
// broadcasting and the other pod and byte 3 the case, each as bit 7 =
// charging, bits 0..6 = level.
//
// A wrong key yields random bytes, so the result is only accepted when it
// agrees with the coarse levels broadcast in the clear: every level both
// carry may differ by at most one 10% step, and at least one must be
// comparable.
func (p *Proximity) Decrypt(key []byte) (Exact, bool) {
	if len(key) != 16 || len(p.Encrypted) != aes.BlockSize {
		return Exact{}, false
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return Exact{}, false
	}
	var plain [aes.BlockSize]byte
	block.Decrypt(plain[:], p.Encrypted)

	cur, other := exactPod(plain[1]), exactPod(plain[2])
	x := Exact{Left: other, Right: cur, Case: exactPod(plain[3])}
	if p.PrimaryLeft {
		x.Left, x.Right = cur, other
	}
	compared := 0
	for _, c := range [][2]Pod{{x.Left, p.Left}, {x.Right, p.Right}, {x.Case, p.Case}} {
		exact, coarse := c[0], c[1]
		if !exact.Known() || !coarse.Known() {
			continue
		}
		if d := exact.Battery - coarse.Battery; d < -10 || d > 10 {
			return Exact{}, false
		}
		compared++
	}
	if compared == 0 {
		return Exact{}, false
	}
	// In-ear state isn't encrypted; keep the clear one.
	x.Left.InEar, x.Right.InEar = p.Left.InEar, p.Right.InEar
	return x, true
}

// exactPod decodes one encrypted battery byte; 0xFF and levels above 100
// mean unknown.
func exactPod(b byte) Pod {
	level := int(b & 0x7F)
	if b == 0xFF || level > 100 {
		return Pod{Battery: -1}
	}
	return Pod{Battery: level, Charging: b&0x80 != 0}
}
