// Package i18n holds the English and Russian translations shared by the Go
// side (tray, notifications) and the web UI.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed locales/*.json
var files embed.FS

// Languages lists the supported languages, in display order.
var Languages = []string{"en", "ru"}

// Fallback is used when a key is missing.
const Fallback = "en"

var (
	once  sync.Once
	dicts map[string]map[string]string
	raw   []byte
)

func load() {
	dicts = make(map[string]map[string]string, len(Languages))
	all := make(map[string]json.RawMessage, len(Languages))
	for _, lang := range Languages {
		b, err := files.ReadFile("locales/" + lang + ".json")
		if err != nil {
			panic(fmt.Sprintf("i18n: missing locale %s: %v", lang, err))
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			panic(fmt.Sprintf("i18n: bad locale %s: %v", lang, err))
		}
		dicts[lang] = m
		all[lang] = b
	}
	raw, _ = json.Marshal(all)
}

// Dict returns the dictionary of a language.
func Dict(lang string) map[string]string {
	once.Do(load)
	return dicts[lang]
}

// JSON returns all dictionaries as {"en": {...}, "ru": {...}} for the UI.
func JSON() []byte {
	once.Do(load)
	return raw
}

// T translates key into lang. Placeholders such as {name} are replaced by the
// key/value pairs in args: T("ru", "notify.connected", "name", "AirPods").
func T(lang, key string, args ...string) string {
	once.Do(load)
	s, ok := dicts[lang][key]
	if !ok {
		s, ok = dicts[Fallback][key]
	}
	if !ok {
		s = key
	}
	if len(args) >= 2 {
		pairs := make([]string, 0, len(args))
		for i := 0; i+1 < len(args); i += 2 {
			pairs = append(pairs, "{"+args[i]+"}", args[i+1])
		}
		s = strings.NewReplacer(pairs...).Replace(s)
	}
	return s
}

// Resolve turns a language setting ("auto", "en", "ru") and the system
// language ("ru-RU", "en_US.UTF-8", ...) into a supported language.
func Resolve(setting, system string) string {
	for _, l := range Languages {
		if setting == l {
			return l
		}
	}
	sys := strings.ToLower(system)
	for _, l := range Languages {
		if strings.HasPrefix(sys, l) {
			return l
		}
	}
	return Fallback
}
