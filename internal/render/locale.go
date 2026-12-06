package render

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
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
// Arabic is measured from the shaped widths of the locale's own font (joinedEms);
// latin under .45 means a headline face, at or over it a body face.
func ems(s string, latin float64) float64 {
	w := 0.0
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case wide(r):
			w += 1.02
		case isRTL(r):
			j := i
			for j < len(rs) && (isRTL(rs[j]) || (rs[j] == ' ' && j+1 < len(rs) && isRTL(rs[j+1]))) {
				j++
			}
			w += joinedEms(rs[i:j], latin < .45)
			i = j - 1
		default:
			w += latin
		}
	}
	return w
}

//go:embed fonts/*-widths.json
var widthFS embed.FS

// shaped holds each Arabic letter's width in its four forms (alone, first, middle,
// last), for the headline and the body face; tools/fonts/locales.py writes it.
var shaped = map[bool]map[rune][4]float64{}
var lamAlef = map[bool][4]float64{}

func init() {
	files, _ := fs.Glob(widthFS, "fonts/*-widths.json")
	for _, f := range files {
		data, _ := widthFS.ReadFile(f)
		var t map[string]map[string][4]float64
		if json.Unmarshal(data, &t) != nil {
			continue
		}
		for role, forms := range t {
			display := role == "display"
			if shaped[display] == nil {
				shaped[display] = map[rune][4]float64{}
			}
			for k, v := range forms {
				if k == "\u0644\u0627" {
					lamAlef[display] = v
					continue
				}
				shaped[display][[]rune(k)[0]] = v
			}
		}
	}
}

// joinsBoth reports letters that join on both sides; rightOnly those that join only
// to the letter before them (alef, dal, ra, waw and their kin).
func rightOnly(r rune) bool {
	switch r {
	case 0x622, 0x623, 0x624, 0x625, 0x627, 0x629, 0x62F, 0x630, 0x631, 0x632, 0x648, 0x649, 0x671:
		return true
	}
	return false
}

func joins(r rune) bool { return r >= 0x620 && r <= 0x64A && r != 0x621 || r == 0x640 || r == 0x671 }

func isAlef(r rune) bool { return r == 0x622 || r == 0x623 || r == 0x625 || r == 0x627 }

// joinedEms adds up a run of Arabic, picking each letter's form from its neighbours.
func joinedEms(rs []rune, display bool) float64 {
	table := shaped[display]
	w := 0.0
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r >= 0x64B && r <= 0x65F || r == 0x670 { // vowel marks sit on the letter
			continue
		}
		prev := i > 0 && joins(rs[i-1]) && !rightOnly(rs[i-1])
		if r == 0x644 && i+1 < len(rs) && isAlef(rs[i+1]) { // lam-alef is one glyph
			f := lamAlef[display]
			if prev {
				w += f[3]
			} else {
				w += f[0]
			}
			i++
			continue
		}
		next := joins(r) && !rightOnly(r) && i+1 < len(rs) && joins(rs[i+1])
		form := 0
		switch {
		case prev && next:
			form = 2
		case next:
			form = 1
		case prev:
			form = 3
		}
		if f, ok := table[r]; ok {
			w += f[form]
		} else if r == ' ' {
			w += .25
		} else {
			w += .5
		}
	}
	return w
}
