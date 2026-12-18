// Package linux is the Linux platform backend: BlueZ over D-Bus for
// devices and BLE advertisements, an L2CAP socket for the AAP control
// channel (full AirPods settings), MPRIS for media control, PulseAudio /
// PipeWire tools for volume and the freedesktop notification service.
//
// This file holds the pure parsing helpers. It is built on every OS so that
// they can be tested anywhere.
package linux

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

var modaliasRe = regexp.MustCompile(`(?i)v([0-9a-f]{4})p([0-9a-f]{4})`)

// parseModalias extracts vendor and product IDs from a BlueZ modalias such
// as "bluetooth:v004Cp2014d0B10".
func parseModalias(s string) (vendor, product uint16, ok bool) {
	m := modaliasRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	v, err1 := strconv.ParseUint(m[1], 16, 16)
	p, err2 := strconv.ParseUint(m[2], 16, 16)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return uint16(v), uint16(p), true
}

// appleDID returns the product ID when a modalias names Apple as the vendor:
// Bluetooth SIG company 0x004C or USB vendor 0x05AC.
func appleDID(modalias string) (uint16, bool) {
	v, p, ok := parseModalias(modalias)
	if !ok {
		return 0, false
	}
	m := strings.ToLower(modalias)
	if (strings.HasPrefix(m, "bluetooth:") && v == 0x004C) || (strings.HasPrefix(m, "usb:") && v == 0x05AC) {
		return p, true
	}
	return 0, false
}

// parseBDAddr turns "AA:BB:CC:DD:EE:FF" into bytes in the same (human) order.
func parseBDAddr(s string) ([6]byte, error) {
	var a [6]byte
	parts := strings.Split(platform.NormalizeAddress(s), ":")
	if len(parts) != 6 {
		return a, fmt.Errorf("invalid Bluetooth address %q", s)
	}
	for i, p := range parts {
		v, err := strconv.ParseUint(p, 16, 8)
		if err != nil || len(p) != 2 {
			return a, fmt.Errorf("invalid Bluetooth address %q", s)
		}
		a[i] = byte(v)
	}
	return a, nil
}

// pactlChannel is one channel of "pactl get-sink-volume" output.
type pactlChannel struct {
	Name  string
	Level float64 // 1.0 = 100 %
}

var pactlChRe = regexp.MustCompile(`([A-Za-z0-9_-]+):\s*(\d+)\s*/\s*\d+%`)

// parsePactlVolume reads the channels from "pactl get-sink-volume" output:
//
//	Volume: front-left: 39321 /  60% / -13.31 dB,   front-right: 26214 /  40% / -23.87 dB
//	        balance -0.33
func parsePactlVolume(out string) []pactlChannel {
	line, _, _ := strings.Cut(out, "\n")
	var chs []pactlChannel
	for _, m := range pactlChRe.FindAllStringSubmatch(line, -1) {
		raw, err := strconv.ParseUint(m[2], 10, 32)
		if err == nil {
			chs = append(chs, pactlChannel{Name: m[1], Level: float64(raw) / pactlNorm})
		}
	}
	return chs
}

// pactlNorm is PA_VOLUME_NORM, the raw value of 100 %.
const pactlNorm = 65536

// pactlRaw formats a level for "pactl set-sink-volume" as a raw integer,
// which avoids any locale or rounding ambiguity.
func pactlRaw(level float64) string {
	return strconv.Itoa(int(math.Round(max(0, level) * pactlNorm)))
}

// stereoLevels returns the left and right levels of a two-channel sink and
// whether the first listed channel is the right one.
func stereoLevels(chs []pactlChannel) (l, r float64, swapped, ok bool) {
	if len(chs) != 2 {
		return 0, 0, false, false
	}
	if chs[0].Name == "front-right" && chs[1].Name == "front-left" {
		return chs[1].Level, chs[0].Level, true, true
	}
	return chs[0].Level, chs[1].Level, false, true
}

// maxLevel returns the loudest channel level.
func maxLevel(chs []pactlChannel) float64 {
	m := 0.0
	for _, c := range chs {
		m = max(m, c.Level)
	}
	return m
}

// parseWpctlVolume reads "Volume: 0.60" (optionally followed by "[MUTED]").
func parseWpctlVolume(out string) (float64, bool) {
	f := strings.Fields(out)
	if len(f) < 2 || f[0] != "Volume:" {
		return 0, false
	}
	v, err := strconv.ParseFloat(f[1], 64)
	return v, err == nil
}

// balanceFromLevels turns left/right channel levels into -1..+1.
func balanceFromLevels(l, r float64) float64 {
	switch {
	case l <= 0 && r <= 0, math.Abs(l-r) < 0.005:
		return 0
	case r < l:
		return -(1 - r/l)
	default:
		return 1 - l/r
	}
}

// levelsFromBalance keeps the louder channel at master.
func levelsFromBalance(master, b float64) (l, r float64) {
	b = min(1, max(-1, b))
	l, r = master, master
	if b < 0 {
		r = master * (1 + b)
	} else if b > 0 {
		l = master * (1 - b)
	}
	return
}

// hasProximity reports whether Apple manufacturer data contains a
// proximity-pairing record (type 0x07).
func hasProximity(data []byte) bool {
	for i := 0; i+1 < len(data); {
		if data[i] == 0x07 {
			return true
		}
		i += 2 + int(data[i+1])
	}
	return false
}

// languageFromEnv returns the user's language from the POSIX locale
// variables ("ru_RU.UTF-8" -> "ru_RU").
func languageFromEnv(get func(string) string) string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		v := get(k)
		if k == "LANGUAGE" {
			v, _, _ = strings.Cut(v, ":")
		}
		v, _, _ = strings.Cut(v, ".")
		v, _, _ = strings.Cut(v, "@")
		if v != "" && v != "C" && v != "POSIX" {
			return v
		}
	}
	return "en_US"
}

// desktopExecArg quotes one argument for the Exec key of a .desktop file
// (Desktop Entry Specification: quoting rules applied after the string
// escape rules, and "%" doubled because it starts field codes).
func desktopExecArg(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	if s != "" && !strings.ContainsAny(s, " \t\n\"'\\><~|&;$*?#()`") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '`', '$':
			b.WriteString(`\\`)
			b.WriteRune(r)
		case '\\':
			b.WriteString(`\\\\`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
