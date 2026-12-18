package ble

import (
	"bytes"
	"crypto/aes"
	"testing"
)

// sealed builds a proximity message whose encrypted block holds plain.
func sealed(t *testing.T, status byte, key, plain []byte) *Proximity {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	enc := make([]byte, 16)
	block.Encrypt(enc, plain)
	// Battery 0x98: broadcasting pod 80%, other 90%; case 0x16: case 60%.
	data := append(mustHex(t, "0719010e20"), status, 0x98, 0x16, 0x31, 0x00, 0x05)
	p, err := ParseManufacturerData(append(data, enc...))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDecryptExactBattery(t *testing.T) {
	key := bytes.Repeat([]byte{0x5A}, 16)
	plain := make([]byte, 16)
	plain[1], plain[2], plain[3] = 83, 0x80|91, 0x80|57

	// Primary left: the broadcasting (left) pod comes first.
	x, ok := sealed(t, 0x2B, key, plain).Decrypt(key)
	if !ok {
		t.Fatal("decrypt failed")
	}
	if x.Left != (Pod{Battery: 83, InEar: true}) || x.Right != (Pod{Battery: 91, Charging: true, InEar: true}) ||
		x.Case != (Pod{Battery: 57, Charging: true}) {
		t.Errorf("exact = %+v", x)
	}

	// Primary right: the first level belongs to the right pod.
	x, ok = sealed(t, 0x0B, key, plain).Decrypt(key)
	if !ok || x.Right.Battery != 83 || x.Left.Battery != 91 {
		t.Errorf("flipped = %+v, %v", x, ok)
	}

	// A wrong key gives random levels that disagree with the clear ones.
	if _, ok := sealed(t, 0x2B, key, plain).Decrypt(bytes.Repeat([]byte{0x11}, 16)); ok {
		t.Error("wrong key accepted")
	}
	// Levels more than one step away from the broadcast ones are rejected.
	far := append([]byte(nil), plain...)
	far[1] = 40
	if _, ok := sealed(t, 0x2B, key, far).Decrypt(key); ok {
		t.Error("implausible level accepted")
	}
	// Nothing comparable: rejected.
	unknown := append([]byte(nil), plain...)
	unknown[1], unknown[2], unknown[3] = 0xFF, 0x7F, 0xFF
	if _, ok := sealed(t, 0x2B, key, unknown).Decrypt(key); ok {
		t.Error("all-unknown levels accepted")
	}
	// A message without the encrypted block, or a short key.
	p, _ := ParseManufacturerData(mustHex(t, "0719010e202b9816"))
	if _, ok := p.Decrypt(key); ok {
		t.Error("short message decrypted")
	}
	if _, ok := sealed(t, 0x2B, key, plain).Decrypt(key[:8]); ok {
		t.Error("short key accepted")
	}
}
