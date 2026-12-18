package linux

import (
	"math"
	"testing"
)

func TestParseModalias(t *testing.T) {
	v, p, ok := parseModalias("bluetooth:v004Cp2014d0B10")
	if !ok || v != 0x004C || p != 0x2014 {
		t.Fatalf("got %04X %04X %v", v, p, ok)
	}
	if _, _, ok := parseModalias(""); ok {
		t.Fatal("empty modalias parsed")
	}
	if p, ok := appleDID("bluetooth:v004Cp200Ed0100"); !ok || p != 0x200E {
		t.Fatalf("appleDID bluetooth: %04X %v", p, ok)
	}
	if p, ok := appleDID("usb:v05ACp0001d0001"); !ok || p != 0x0001 {
		t.Fatalf("appleDID usb: %04X %v", p, ok)
	}
	if _, ok := appleDID("usb:v004Cp0001d0001"); ok {
		t.Fatal("USB vendor 0x004C is not Apple")
	}
	if _, ok := appleDID("bluetooth:v0075p0100d0200"); ok {
		t.Fatal("Samsung reported as Apple")
	}
}

func TestParseBDAddr(t *testing.T) {
	a, err := parseBDAddr("aa:bb:cc:dd:ee:0f")
	if err != nil || a != [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0x0F} {
		t.Fatalf("got %X %v", a, err)
	}
	for _, bad := range []string{"", "AA:BB:CC:DD:EE", "AA:BB:CC:DD:EE:GG", "AAA:BB:CC:DD:EE:F"} {
		if _, err := parseBDAddr(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParsePactlVolume(t *testing.T) {
	out := "Volume: front-left: 39321 /  60% / -13.31 dB,   front-right: 26214 /  40% / -23.87 dB\n        balance -0.33\n"
	chs := parsePactlVolume(out)
	if len(chs) != 2 || chs[0].Name != "front-left" || chs[1].Name != "front-right" {
		t.Fatalf("got %+v", chs)
	}
	l, r, swapped, ok := stereoLevels(chs)
	if !ok || swapped || math.Abs(l-0.6) > 0.001 || math.Abs(r-0.4) > 0.001 {
		t.Fatalf("stereo %v %v %v %v", l, r, swapped, ok)
	}
	if b := balanceFromLevels(l, r); math.Abs(b-(-1.0/3)) > 0.01 {
		t.Fatalf("balance %v", b)
	}
	if m := maxLevel(chs); math.Abs(m-0.6) > 0.001 {
		t.Fatalf("max %v", m)
	}
	mono := parsePactlVolume("Volume: mono: 65536 / 100% / 0.00 dB\n")
	if len(mono) != 1 || mono[0].Level != 1 {
		t.Fatalf("mono %+v", mono)
	}
	if _, _, _, ok := stereoLevels(mono); ok {
		t.Fatal("mono reported as stereo")
	}
	if got := pactlRaw(0.5); got != "32768" {
		t.Fatalf("raw %q", got)
	}
	if v, ok := parseWpctlVolume("Volume: 0.45 [MUTED]\n"); !ok || v != 0.45 {
		t.Fatalf("wpctl %v %v", v, ok)
	}
	if _, ok := parseWpctlVolume("garbage"); ok {
		t.Fatal("garbage parsed")
	}
}

func TestBalanceRoundTrip(t *testing.T) {
	for _, b := range []float64{-0.9, -0.5, 0, 0.25, 0.9} {
		l, r := levelsFromBalance(0.8, b)
		if got := balanceFromLevels(l, r); math.Abs(got-b) > 1e-9 {
			t.Errorf("balance %v -> %v,%v -> %v", b, l, r, got)
		}
	}
	if l, r := levelsFromBalance(0.5, -1); l != 0.5 || r != 0 {
		t.Errorf("full left: %v %v", l, r)
	}
}

func TestLanguageFromEnv(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"LANG": "ru_RU.UTF-8"}, "ru_RU"},
		{map[string]string{"LC_ALL": "C", "LANGUAGE": "de:en"}, "de"},
		{map[string]string{"LC_MESSAGES": "sr_RS@latin"}, "sr_RS"},
		{map[string]string{}, "en_US"},
	}
	for _, c := range cases {
		if got := languageFromEnv(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%v: got %q, want %q", c.env, got, c.want)
		}
	}
}

func TestHasProximity(t *testing.T) {
	if !hasProximity([]byte{0x10, 0x02, 0xAA, 0xBB, 0x07, 0x01, 0x00}) {
		t.Fatal("proximity record not found")
	}
	if hasProximity([]byte{0x10, 0x05, 0x01}) {
		t.Fatal("false positive")
	}
}

func TestDesktopExecArg(t *testing.T) {
	cases := map[string]string{
		"/usr/bin/syncpods":              "/usr/bin/syncpods",
		"/home/a b/syncpods":             `"/home/a b/syncpods"`,
		`/opt/x$y/sync"pods`:             `"/opt/x\\$y/sync\\"pods"`,
		`/opt/back\slash`:                `"/opt/back\\\\slash"`,
		"/home/u/100%/syncpods":          "/home/u/100%%/syncpods",
		"/home/u/My Apps (old)/syncpods": `"/home/u/My Apps (old)/syncpods"`,
	}
	for in, want := range cases {
		if got := desktopExecArg(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
