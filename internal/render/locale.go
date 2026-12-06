package render

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Every word on the cards comes from a locale file in locales/. English is the
// default and the reference: a key missing from another locale falls back to it,
// and a test fails on any key a locale is missing. Other languages are opt-in with
// --lang, because a translation can push text out of a card's layout.

//go:embed locales/*.json
var localeFS embed.FS

// locale is one language: its strings, its direction and the fonts its script needs.
type locale struct {
	Code    string            `json:"code"`
	Name    string            `json:"name"` // in its own language
	Dir     string            `json:"dir"`  // "ltr" or "rtl"
	Display string            `json:"display_font"`
	Body    string            `json:"body_font"`
	Fonts   []face            `json:"fonts"`
	S       map[string]string `json:"strings"`
}

type face struct {
	Family string `json:"family"`
	File   string `json:"file"`
	Weight string `json:"weight"` // a CSS weight or range, e.g. "400" or "700 900"
}

var (
	localesOnce sync.Once
	locales     map[string]*locale
)

func loadLocales() {
	locales = map[string]*locale{}
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		data, err := localeFS.ReadFile("locales/" + e.Name())
		if err != nil {
			panic(err)
		}
		var l locale
		if err := json.Unmarshal(data, &l); err != nil {
			panic(fmt.Sprintf("locales/%s: %v", e.Name(), err)) // embedded at build time; a test parses them all
		}
		locales[l.Code] = &l
	}
}

// Langs lists the locale codes, English first.
func Langs() []string {
	localesOnce.Do(loadLocales)
	var out []string
	for c := range locales {
		if c != "en" {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return append([]string{"en"}, out...)
}

func getLocale(code string) *locale {
	localesOnce.Do(loadLocales)
	if l, ok := locales[code]; ok {
		return l
	}
	return locales["en"]
}

func (o Opts) locale() *locale { return getLocale(o.Lang) }

func (l *locale) rtl() bool { return l.Dir == "rtl" }

// raw finds key in this locale, then in English.
func (l *locale) raw(key string) (string, bool) {
	if v, ok := l.S[key]; ok {
		return v, true
	}
	v, ok := getLocale("en").S[key]
	return v, ok
}

// t is the string for key, with args filled in the fmt way. Translations may reorder
// arguments with %[2]s.
func (l *locale) t(key string, args ...any) string {
	f, ok := l.raw(key)
	if !ok {
		return key
	}
	if len(args) == 0 || !strings.Contains(f, "%") {
		return f
	}
	return fmt.Sprintf(f, args...)
}

// n is t for a count: key + ".one" when n is 1 and the locale has that form. Languages
// without plurals simply leave ".one" out.
func (l *locale) n(key string, n int, args ...any) string {
	if n == 1 {
		one := key + ".one"
		_, own := l.S[key]
		if v, ok := l.S[one]; ok || !own {
			if !ok {
				v, ok = getLocale("en").S[one]
			}
			if ok {
				if !strings.Contains(v, "%") {
					return v
				}
				return fmt.Sprintf(v, args...)
			}
		}
	}
	return l.t(key, args...)
}

// list picks the i-th entry of a comma-separated list key, such as month names.
func (l *locale) list(key string, i int) string {
	parts := strings.Split(l.t(key), ",")
	if i < 0 || i >= len(parts) {
		return ""
	}
	return strings.TrimSpace(parts[i])
}

// date writes a month and day the locale's way.
func (l *locale) date(month, day int) string {
	return l.t("date", l.list("months.short", month-1), day, month)
}

// wide reports runes set about 1em wide: CJK ideographs, kana, Hangul and full-width forms.
func wide(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

func isRTL(r rune) bool { return unicode.In(r, unicode.Arabic, unicode.Hebrew) }

func hasRTL(s string) bool {
	for _, r := range s {
		if isRTL(r) {
			return true
		}
	}
	return false
}

// ems is how wide s runs, in ems, given how wide one Latin character of the font is.
func ems(s string, latin float64) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case wide(r):
			w += 1.02
		case isRTL(r):
			w += latin * 1.4 // the Kufi faces run wide
		default:
			w += latin
		}
	}
	return w
}
