package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestLocalesHaveSameKeys(t *testing.T) {
	en, ru := Dict("en"), Dict("ru")
	if len(en) == 0 || len(ru) == 0 {
		t.Fatal("empty dictionary")
	}
	var missing []string
	for k := range en {
		if _, ok := ru[k]; !ok {
			missing = append(missing, "ru: "+k)
		}
	}
	for k := range ru {
		if _, ok := en[k]; !ok {
			missing = append(missing, "en: "+k)
		}
	}
	for lang, d := range map[string]map[string]string{"en": en, "ru": ru} {
		for k, v := range d {
			if strings.TrimSpace(v) == "" {
				missing = append(missing, lang+": empty "+k)
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("locale mismatch:\n%s", strings.Join(missing, "\n"))
	}
}

func TestPlaceholdersMatch(t *testing.T) {
	re := regexp.MustCompile(`\{[a-zA-Z]+\}`)
	en, ru := Dict("en"), Dict("ru")
	for k, v := range en {
		a := re.FindAllString(v, -1)
		b := re.FindAllString(ru[k], -1)
		sort.Strings(a)
		sort.Strings(b)
		if strings.Join(a, ",") != strings.Join(b, ",") {
			t.Errorf("%s: placeholders differ: en %v, ru %v", k, a, b)
		}
	}
}

// TestUIKeysExist checks that every literal t('key') in the web UI and every
// key built from known lists has a translation.
func TestUIKeysExist(t *testing.T) {
	dir := filepath.Join("..", "ui", "web", "assets", "js")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	en := Dict("en")
	lit := regexp.MustCompile(`\bt\('([a-zA-Z0-9.\-]+)'`)
	var src strings.Builder
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
		for _, m := range lit.FindAllStringSubmatch(string(b), -1) {
			if strings.HasSuffix(m[1], ".") {
				continue // prefix of a key built at runtime, checked below
			}
			if _, ok := en[m[1]]; !ok {
				t.Errorf("%s: missing key %q", e.Name(), m[1])
			}
		}
	}

	// Keys built at runtime.
	all := src.String()
	start := strings.Index(all, "const RAW = [")
	end := strings.Index(all[start:], "];")
	if start < 0 || end < 0 {
		t.Fatal("feature list not found")
	}
	all = all[start : start+end]
	features := regexp.MustCompile(`\['([a-zA-Z]+)', '([a-z]+)', '(?:yes|exp|driver|native|planned|no)'`)
	groups := map[string]bool{}
	for _, m := range features.FindAllStringSubmatch(all, -1) {
		need(t, en, "f."+m[1])
		groups[m[2]] = true
	}
	if len(groups) == 0 {
		t.Fatal("feature list not found")
	}
	for g := range groups {
		need(t, en, "fg."+g)
	}
	lists := map[string][]string{
		"st.":              {"yes", "exp", "driver", "native", "planned", "na", "no"},
		"nav.":             {"overview", "noise", "controls", "audio", "battery", "devices", "about", "features", "settings", "support", "driver"},
		"mode.":            {"off", "transparency", "adaptive", "anc", "off.d", "transparency.d", "adaptive.d", "anc.d"},
		"part.":            {"left", "right", "case", "single"},
		"short.":           {"left", "right", "case", "single"},
		"platform.":        {"windows", "linux", "android", "demo"},
		"aapState.":        {"unavailable", "connecting", "connected", "error"},
		"modelSource.":     {"override", "did", "ble", "name", "number", "unknown"},
		"battery.source.":  {"aap", "ble", "ble-exact", "none", "aap.d", "ble.d", "ble-exact.d", "none.d"},
		"sound.":           {"balanced", "bright", "dark", "ocean", "rain", "stream"},
		"settings.theme.":  {"auto", "light", "dark"},
		"press.speed.":     {"0", "1", "2"},
		"press.holdDur.":   {"0", "1", "2"},
		"reset.":           {"1", "2", "3", "4", "5"},
		"badge.":           {"exp", "new", "root"},
		"press.swipeDur.":  {"0", "1", "2"},
		"mic.":             {"0", "1", "2"},
		"demo.":            {"remove-left", "insert-left", "remove-both", "insert-both", "case-both", "low-battery", "charge", "conversation", "toggle-playback", "incoming-call", "end-call", "incoming-message", "nod", "shake"},
		"err.":             {"invalid", "cycle-min", "name-invalid", "keys-invalid", "no-device", "no-control", "not-supported", "connect-failed", "send-failed", "failed", "busy", "share-no-airpods", "share-failed"},
		"announce.":        {"call", "callGestures", "unknownCaller", "message", "messageFrom", "messageApp", "test"},
		"aap.unsupported.": {"windows", "android", "generic"},
		"color.":           {"white", "black", "red", "blue", "pink", "gray", "silver", "gold", "rose-gold", "space-gray", "dark-blue", "light-blue", "yellow"},
		"settings.tip.":    {"windows.t", "windows.d", "linux.t", "linux.d", "android.t", "android.d", "demo.t", "demo.d"},
		"driver.err.":      {"cancelled", "secure-boot", "test-mode", "missing", "firmware", "bitlocker", "failed"},
		"driver.warn.":     {"1", "2", "3", "4", "5", "6"},
	}
	for prefix, keys := range lists {
		for _, k := range keys {
			need(t, en, prefix+k)
		}
	}
}

func need(t *testing.T, d map[string]string, key string) {
	t.Helper()
	if _, ok := d[key]; !ok {
		t.Errorf("missing key %q", key)
	}
}

func TestResolve(t *testing.T) {
	cases := []struct{ setting, system, want string }{
		{"auto", "ru-RU", "ru"},
		{"auto", "en_US.UTF-8", "en"},
		{"auto", "de-DE", "en"},
		{"ru", "en-US", "ru"},
		{"en", "ru-RU", "en"},
		{"xx", "ru_RU.UTF-8", "ru"},
	}
	for _, c := range cases {
		if got := Resolve(c.setting, c.system); got != c.want {
			t.Errorf("Resolve(%q, %q) = %q, want %q", c.setting, c.system, got, c.want)
		}
	}
	if got := T("ru", "notify.connected", "name", "AirPods"); got != "AirPods подключены" {
		t.Errorf("T = %q", got)
	}
}
