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
	// The adapter's own Device ID: BlueZ's default vs Apple's.
	for in, want := range map[string]bool{"bluetooth:v004Cp0000d0000": true, "BLUETOOTH:V004CP0000D0000": true,
		"usb:v1D6Bp0246d0548": false, "usb:v05ACp0001d0001": false, "": false} {
		if appleDeviceID(in) != want {
			t.Errorf("appleDeviceID(%q) = %v", in, !want)
		}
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

const pactlSinksPipeWire = `Sink #48
	State: RUNNING
	Name: alsa_output.pci-0000_00_1f.3.analog-stereo
	Description: Built-in Audio Analog Stereo
	Driver: PipeWire
	Properties:
		device.bus = "pci"
		device.description = "Built-in Audio"

Sink #71
	State: SUSPENDED
	Name: bluez_output.AC_DE_48_00_11_22.1
	Description: AirPods Pro
	Driver: PipeWire
	Properties:
		api.bluez5.address = "AC:DE:48:00:11:22"
		device.api = "bluez5"

Sink #80
	State: IDLE
	Name: auto_null
	Description: Dummy Output
`

const pactlSinksPulse = `Sink #3
	State: IDLE
	Name: bluez_sink.C8_2A_14_00_33_44.a2dp_sink
	Description: Beats Studio Pro
	Driver: module-bluez5-device.c
	Properties:
		bluetooth.protocol = "a2dp_sink"
		device.string = "C8:2A:14:00:33:44"
		device.bus = "bluetooth"
`

func TestParsePactlSinks(t *testing.T) {
	s := parsePactlSinks(pactlSinksPipeWire)
	if len(s) != 2 {
		t.Fatalf("got %d sinks: %+v", len(s), s)
	}
	if s[0].Name != "alsa_output.pci-0000_00_1f.3.analog-stereo" || s[0].Bluetooth || s[0].Address != "" || s[0].Description != "Built-in Audio Analog Stereo" {
		t.Errorf("speakers: %+v", s[0])
	}
	if s[1].Description != "AirPods Pro" || !s[1].Bluetooth || s[1].Address != "AC:DE:48:00:11:22" {
		t.Errorf("AirPods: %+v", s[1])
	}
	p := parsePactlSinks(pactlSinksPulse)
	if len(p) != 1 || !p[0].Bluetooth || p[0].Address != "C8:2A:14:00:33:44" || p[0].Name != "bluez_sink.C8_2A_14_00_33_44.a2dp_sink" {
		t.Errorf("PulseAudio: %+v", p)
	}
	if got := pactlColumn("12\tmodule-combine-sink\tsink_name=x\n13\tmodule-null-sink\n"); len(got) != 2 || got[0] != "12" || got[1] != "13" {
		t.Errorf("pactlColumn = %v", got)
	}
	if got := pactlDefaultSink("Server Name: PulseAudio (on PipeWire 1.0.5)\nDefault Sink: bluez_output.AC_DE_48_00_11_22.1\nDefault Source: x\n"); got != "bluez_output.AC_DE_48_00_11_22.1" {
		t.Errorf("default sink = %q", got)
	}
}

func TestNoteAlert(t *testing.T) {
	a, ok := noteAlert(desktopNote{App: "Telegram Desktop", Summary: "Kim", Body: "See you <b>soon</b> &amp; bye", Urgency: 1, Category: "im.received"})
	if !ok || a.Title != "Kim" || a.Body != "See you soon & bye" || a.App != "Telegram Desktop" || a.Kind != "message" || a.Key == "" {
		t.Errorf("message: %+v %v", a, ok)
	}
	for name, n := range map[string]desktopNote{
		"own":        {App: "SyncPods", Summary: "AirPods connected", Urgency: 1},
		"osd":        {App: "gnome-shell", Summary: "Volume", Urgency: 1, Synchronous: true},
		"transient":  {App: "x", Summary: "y", Urgency: 1, Transient: true},
		"low":        {App: "x", Summary: "Update available", Urgency: 0},
		"device":     {App: "x", Summary: "USB drive", Urgency: 1, Category: "device.added"},
		"network":    {App: "nm", Summary: "Connected", Urgency: 1, Category: "network.connected"},
		"empty":      {App: "x", Urgency: 1},
		"desktopEnt": {App: "x", DesktopEntry: "syncpods", Summary: "y", Urgency: 1},
	} {
		if _, ok := noteAlert(n); ok {
			t.Errorf("%s: should not be announced", name)
		}
	}
}
