// Package render draws the sheets as self-contained SVG and wraps them in an offline HTML story.
package render

import (
	"fmt"
	"html"
	"strings"
	"unicode"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Opts are the presentation choices that are not in the stats.
type Opts struct {
	Handle string // shown in the title strip, e.g. "@_cloudranger"
	Stock  string // paper for every sheet, one of Stocks(); "" or "mixed" gives each sheet its own
	// EmbedFonts inlines the fonts into each SVG, for sheets used on their own
	// (README, wall). The story inlines them once in its <head> instead.
	EmbedFonts bool
	Lang       string // locale code, one of Langs(); "" is English
	Weekend    string // one of Weekends(); "" is Saturday and Sunday
	RepoNames  bool   // name repos on the sites sheet; otherwise they are "repo A", "repo B"...
}

// Sheet geometry, in SVG user units (1 unit = 1 px at 1080×1350).
const (
	W, H   = 1080, 1350
	frame  = 48  // drawing frame inset
	margin = 97  // content inset
	stripH = 150 // title strip height
)

// Colors from design/tokens.css.
const (
	cyanotype = "#1D3FA8"
	chalk     = "#EAF0FB"
	navy      = "#0C1838"
	yellow    = "#FFE14D"
	pink      = "#FF3D8B"
	hivis     = "#FF5B14"
	kraft     = "#C8A46E"
)

// paper is a sheet's stock: background, ink, one loud accent, tones for a series
// (the harness bars), whether it is dark, and whether it carries the blueprint grid.
type paper struct {
	bg, ink, accent string
	tones           [4]string
	dark, grid      bool
}

var stocks = map[string]paper{
	"cyanotype":  {cyanotype, chalk, yellow, [4]string{chalk, yellow, pink, navy}, true, true},
	"whiteprint": {chalk, navy, hivis, [4]string{navy, hivis, yellow, cyanotype}, false, false},
	"riso":       {pink, navy, yellow, [4]string{navy, yellow, chalk, cyanotype}, false, false},
	"night":      {navy, chalk, hivis, [4]string{chalk, hivis, yellow, pink}, true, false},
	"kraft":      {kraft, navy, yellow, [4]string{navy, yellow, pink, cyanotype}, false, true},
}

// mixedStock is the default set: each sheet on the stock that suits it.
var mixedStock = map[string]string{"cover": "cyanotype", "vibes": "riso", "crew": "cyanotype", "diary": "whiteprint", "shifts": "night", "plumbing": "cyanotype", "bom": "whiteprint", "sites": "kraft", "machines": "riso", "exploded": "night"}

// Stocks lists the paper choices, the default first.
func Stocks() []string { return []string{"mixed", "cyanotype", "whiteprint", "riso", "night", "kraft"} }

func (o Opts) paper(id string) paper {
	if p, ok := stocks[o.Stock]; ok {
		return p
	}
	return stocks[mixedStock[id]]
}

// on is the color that reads on top of a tone: the paper itself on a light stock, chalk on a dark one.
func (p paper) on(tone string) string {
	if tone == navy || tone == cyanotype {
		if p.dark {
			return chalk
		}
		return p.bg
	}
	return navy
}

// sheet is one poster being drawn. Text and lines take the paper's ink unless told otherwise.
type sheet struct {
	strings.Builder
	paper
	loc  *locale
	id   string
	w, h int
}

// newSheet opens a portrait sheet; see newSheetSized.
func newSheet(id string, o Opts) *sheet { return newSheetSized(id, o, W, H) }

// newSheetSized opens the SVG with the shared styles and defs, the paper and the drawing frame.
// The animation classes run by default, so a sheet animates on its own (in a README);
// the story adds class "wait" and removes it when the sheet scrolls into view. Setting
// --t and --play:paused on the root shows the sheet t seconds in: export draws frames so.
func newSheetSized(id string, o Opts, w, h int) *sheet {
	p := o.paper(id)
	s := &sheet{paper: p, loc: o.locale(), id: id, w: w, h: h}
	s.f(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" class="sheet sheet-%s" role="img" aria-label="builderwrapped: %s">`, w, h, w, h, id, id)
	s.WriteString("<style>\n")
	if o.EmbedFonts {
		s.WriteString(FontFaceCSS(o.Lang))
	}
	s.f(".display{font-family:%s;letter-spacing:-.02em}\n.hero{letter-spacing:-.03em}\n.body{font-family:%s}\n",
		familyCSS(`"Big Shoulders Display"`, s.loc.Display, `"Arial Narrow","Roboto Condensed",sans-serif`),
		familyCSS(`"Instrument Sans"`, s.loc.Body, `system-ui,-apple-system,"Segoe UI",sans-serif`))
	if s.loc.rtl() { // letter-spacing pulls joined Arabic letters apart
		s.WriteString(".display,.hero{letter-spacing:0}\n")
	}
	s.WriteString(`.line{stroke-dasharray:var(--len);stroke-dashoffset:var(--len);animation:draw 1.6s cubic-bezier(.6,0,.2,1) calc(var(--d,.2s) - var(--t,0s)) forwards}
.grow{transform-box:fill-box;transform-origin:left;transform:scaleX(0);animation:grow 1.1s cubic-bezier(.6,0,.2,1) calc(.2s + var(--i,0)*.12s - var(--t,0s)) forwards}
.cell{transform-box:fill-box;transform-origin:center;animation:cell .28s ease-out calc(var(--n)*4ms - var(--t,0s)) both}
.cell.s{animation:cell .28s ease-out calc(var(--n)*4ms - var(--t,0s)) both,lit .35s ease-out calc(1.55s + var(--k)*12ms - var(--t,0s)) both}
.late{animation:show .4s ease-out calc(var(--d,2.3s) - var(--t,0s)) both}
.line,.grow,.cell,.cell.s,.late{animation-play-state:var(--play,running)}
.wait .line,.wait .grow{animation:none}
.wait .cell,.wait .late{animation:none;opacity:0}
@keyframes draw{to{stroke-dashoffset:0}}
@keyframes grow{to{transform:none}}
@keyframes cell{from{opacity:0;transform:scale(.4)}}
@keyframes lit{from{fill:transparent}}
@keyframes show{from{opacity:0}}
@media (prefers-reduced-motion:reduce){.line,.grow,.cell,.late{animation:none;stroke-dashoffset:0;transform:none}}
</style>`)
	s.f(`<defs><pattern id="hatch" width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="10" stroke="%s" stroke-width="3"/></pattern>`, p.ink)
	s.f(`<pattern id="grid" width="32" height="32" patternUnits="userSpaceOnUse"><path d="M32 0H0V32" fill="none" stroke="%s" stroke-opacity=".12" stroke-width="1"/></pattern></defs>`, p.ink)
	s.f(`<rect width="%d" height="%d" fill="%s"/>`, w, h, p.bg)
	if p.grid {
		s.f(`<rect width="%d" height="%d" fill="url(#grid)"/>`, w, h)
	}
	s.f(`<g fill="%s" stroke="none">`, p.ink)
	s.rect(frame, frame, w-2*frame, h-2*frame, "none", 2)
	for _, c := range [][2]int{{31, 31}, {w - 31, 31}, {31, h - 31}, {w - 31, h - 31}} {
		s.f(`<path d="M%d %dv32M%d %dh32" stroke="%s" stroke-width="2"/>`, c[0], c[1]-16, c[0]-16, c[1], p.ink)
	}
	return s
}

// f writes formatted markup.
func (s *sheet) f(format string, a ...any) { fmt.Fprintf(s, format, a...) }

// text writes one line. font is a class list: "display", "display hero" or "body".
//
// Right-to-left text keeps its place in the layout: it gets direction="rtl" so its
// words come out in reading order, and its anchor is swapped so it still grows away
// from x the way the layout expects (start in RTL is the right-hand end).
func (s *sheet) text(x, y, size int, font string, weight int, str string, attrs ...string) {
	s.f(`<text x="%d" y="%d" class="%s" font-size="%d" font-weight="%d" %s>%s</text>`,
		x, y, font, size, weight, strings.Join(s.bidi(str, attrs), " "), html.EscapeString(str))
}

// bidi adds direction and swaps the anchor for text with right-to-left letters.
func (s *sheet) bidi(str string, attrs []string) []string {
	if !hasRTL(str) {
		return attrs
	}
	out, anchored := []string{`direction="rtl"`}, false
	for _, a := range attrs {
		switch a {
		case `text-anchor="end"`:
			a, anchored = `text-anchor="start"`, true
		case `text-anchor="middle"`:
			anchored = true
		}
		out = append(out, a)
	}
	if !anchored {
		out = append(out, `text-anchor="end"`)
	}
	return out
}

// wrap writes str over as many lines as it needs, at most perLine characters each,
// and returns the y below the last line.
func (s *sheet) wrap(x, y, size int, font string, weight int, str string, perLine int, attrs ...string) int {
	for _, line := range wrapWords(str, perLine) {
		s.text(x, y, size, font, weight, line, attrs...)
		y += size * 6 / 5
	}
	return y
}

// chips sets commands as code on tinted chips, flowing left to right from x and onto
// a new line past width, and returns the y below the last row.
func (s *sheet) chips(x, y, width int, cmds []string) int {
	const size, h, gap = 20, 32, 8
	cx := x
	for _, c := range cmds {
		w := int(float64(len(c))*.6*size) + 16 // monospace: 0.6em a character
		if cx > x && cx+w > x+width {
			cx, y = x, y+h+gap
		}
		s.f(`<rect x="%d" y="%d" width="%d" height="%d" rx="4" fill="%s" opacity=".18"/>`, cx, y-h+9, w, h, s.ink)
		s.f(`<text x="%d" y="%d" font-size="%d" fill="%s" font-family="ui-monospace,SFMono-Regular,Menlo,Consolas,monospace" direction="ltr">%s</text>`,
			cx+8, y, size, s.ink, html.EscapeString(c))
		cx += w + gap
	}
	return y + h
}

// lockup draws the wordmark as the teaser and site set it: "builderwrapped" in Big
// Shoulders Black, a hi-vis rule under it, and the year beside it. The word is fitted
// to a fixed width so the rule always matches it, whatever font the viewer falls back to.
func (s *sheet) lockup(x, baseline, size, year int) {
	w := size * 48 / 10
	s.f(`<text x="%d" y="%d" class="display" font-size="%d" font-weight="900" textLength="%d" lengthAdjust="spacingAndGlyphs">builderwrapped</text>`,
		x, baseline, size, w)
	rule := hivis
	if s.bg == pink { // hi-vis disappears on riso pink; the ink rule still reads as the lockup
		rule = s.ink
	}
	s.f(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`, x, baseline+size/5, w, max(3, size/9), rule)
	s.text(x+w+size/3, baseline, size, "display", 900, fmt.Sprint(year))
}

func (s *sheet) rect(x, y, w, h int, fill string, stroke int) {
	s.f(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s" stroke="%s" stroke-width="%d"/>`, x, y, w, h, fill, s.ink, stroke)
}

func (s *sheet) line(x1, y1, x2, y2, width int) {
	s.f(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="%d"/>`, x1, y1, x2, y2, s.ink, width)
}

// heroText is the top of a sheet: act label, big number, caption.
type heroText struct {
	label, number, caption string
	unit                   string // set smaller after the number, e.g. "GB"
	color                  string // number color; the paper's ink when empty
	overprint              string // a misregistered second impression, riso style
}

// hero writes the sheet's act label, its big number and a caption, spaced from the
// number's size so the comma's tail never reaches the caption. It returns the y
// below the caption, where the sheet's content can start.
func (s *sheet) hero(h heroText) (contentTop int) {
	const labelY, numberSize, captionSize = 160, 335, 39
	numberY := labelY + numberSize*9/10              // cap height of Big Shoulders is ~0.8em
	captionY := numberY + numberSize/5 + captionSize // clear the comma's descender
	// Right-to-left locales set the top of the sheet from the right edge.
	x, dir, anchor := margin, 1, ""
	if s.loc.rtl() {
		x, dir, anchor = W-margin, -1, `text-anchor="end"`
	}
	s.text(x, labelY, fitBold(h.label, W-2*margin, 45), "display", 700, h.label, anchor)
	number := func(nx, y int, attrs string) {
		unit := ""
		if h.unit != "" {
			unit = fmt.Sprintf(`<tspan font-size="%d" dx="12">%s</tspan>`, numberSize*2/5, html.EscapeString(h.unit))
		}
		s.f(`<text x="%d" y="%d" class="display hero" font-size="%d" font-weight="900" %s %s>%s%s</text>`,
			nx, y, numberSize, anchor, attrs, html.EscapeString(h.number), unit)
	}
	switch {
	case h.overprint != "":
		blend := "multiply" // ink darkens the accent on light paper, lightens it on dark
		if s.dark {
			blend = "screen"
		}
		number(x+5*dir, numberY+9, `fill="`+h.overprint+`"`)
		number(x-6*dir, numberY, `style="mix-blend-mode:`+blend+`"`)
	case h.color != "":
		number(x-6*dir, numberY, `fill="`+h.color+`"`)
	default:
		number(x-6*dir, numberY, "")
	}
	// A short number ("9") leaves the line beside it empty, so the caption moves up
	// next to it, its last line on the number's baseline.
	numW := int(numberEms(h.number) * numberSize)
	if h.unit == "" && numW < (W-2*margin)*2/5 {
		cx := x + (numW+48)*dir
		perLine := (W - 2*margin - numW - 48) * 19 / (captionSize * 10)
		lines := wrapWords(h.caption, perLine)
		y := numberY - (len(lines)-1)*captionSize*6/5
		s.wrap(cx, y, captionSize, "body", 400, h.caption, perLine, anchor)
		return numberY + 70
	}
	below := s.wrap(x, captionY, captionSize, "body", 400, h.caption, 44, anchor)
	return below + 40
}

// fact is one figure in a sheet's bottom row.
type fact struct{ value, label string }

// facts writes a row of figures above the title strip, under a rule.
func (s *sheet) facts(fs ...fact) {
	const top = H - frame - stripH - 190
	s.line(margin, top, W-margin, top, 2)
	colW := (W - 2*margin) / len(fs)
	// One size for the row, the largest at which every figure fits, so the figures
	// read as a set instead of shrinking one by one.
	size := 74
	for _, f := range fs {
		size = min(size, fitSize(f.value, colW-16, 74))
	}
	// Arabic figures carry letters that drop below the line ("50 يوم"), so the row
	// rides higher to keep them off the labels.
	valueY := top + 95
	for _, f := range fs {
		if hasRTL(f.value) {
			valueY = top + 95 - size/4
		}
	}
	for i, f := range fs {
		x := margin + i*colW
		s.text(x, valueY, size, "display", 900, f.value)
		// Labels get two lines; a longer one is set smaller until it fits in two.
		size := 24
		for size > 16 && len(wrapWords(f.label, (colW-12)*19/(size*10))) > 2 {
			size -= 2
		}
		s.wrap(x, top+132, size, "body", 400, f.label, (colW-12)*19/(size*10))
	}
}

// close draws the title strip, the signature element of every sheet, and ends the SVG.
func (s *sheet) close(st *scan.Stats, o Opts, source string) string {
	y0 := s.h - frame - stripH
	x0, x1 := frame, s.w-frame
	ratios := []float64{1.45, 1.55, 1.8, .75, .75}
	var total float64
	for _, r := range ratios {
		total += r
	}
	s.line(x0, y0, x1, y0, 2)
	x := float64(x0)
	cols := make([]int, len(ratios))
	for i, r := range ratios {
		cols[i] = int(x)
		x += r / total * float64(x1-x0)
		if i < len(ratios)-1 {
			s.line(int(x), y0, int(x), s.h-frame, 2)
		}
	}
	const pad = 18
	mid := y0 + stripH/2
	l := s.loc
	handle := o.Handle
	if handle == "" {
		handle = l.t("strip.handle")
	}
	s.text(cols[0]+pad, mid+4, 38, "display", 700, handle)
	s.lockup(cols[0]+pad, mid+32, 22, st.Year)
	harnesses := harnessList(l, st)
	if ems(harnesses, .53) > 24*.53 && s.w > W { // the wide card has room for one line only
		harnesses = l.t("strip.n_harnesses", len(st.Harnesses))
	}
	for i, col := range []struct{ key, value string }{
		{l.t("strip.harnesses"), harnesses},
		{l.t("strip.source"), source},
		{l.t("strip.sheet"), sheetLabel(l, st, s.id)},
		{l.t("strip.scale"), l.t("strip.scale_value")},
	} {
		c := cols[i+1] + pad
		s.text(c, mid-22, 17, "body", 400, col.key, `opacity=".75"`)
		if i < 2 {
			colW := cols[i+2] - cols[i+1] - 2*pad
			// Instrument Sans runs ~0.53em a character. Three lines fit; longer text is set smaller.
			size := 21
			for size > 14 && len(wrapWords(col.value, colW*19/(size*10))) > 3 {
				size--
			}
			s.wrap(c, mid+8, size, "body", 400, col.value, colW*19/(size*10))
		} else {
			end := s.w - frame
			if i+2 < len(cols) {
				end = cols[i+2]
			}
			attrs := []string{}
			if i == 2 {
				attrs = append(attrs, `data-sheet-of="`+html.EscapeString(sheetTemplate(l))+`"`)
			}
			s.text(c, mid+22, fitBold(col.value, end-cols[i+1]-2*pad, 36), "display", 700, col.value, attrs...)
		}
	}
	s.WriteString(`</g></svg>`)
	return s.String()
}

func sheetLabel(l *locale, st *scan.Stats, id string) string {
	n, of := sheetNumber(st, id)
	return l.t("strip.sheet_value", n, of)
}

// sheetTemplate is the footer's "Sheet N of M" with {n} and {of} in place of the
// numbers, for the story page to renumber a set with sheets left out.
func sheetTemplate(l *locale) string {
	return strings.NewReplacer("1111111", "{n}", "9999999", "{of}").Replace(l.t("strip.sheet_value", 1111111, 9999999))
}

func harnessList(l *locale, st *scan.Stats) string {
	var names []string
	for _, h := range st.Harnesses {
		names = append(names, h.Name)
	}
	if len(names) == 0 {
		return l.t("strip.none")
	}
	return strings.Join(names, ", ")
}

// wrapWords breaks s into lines of at most perLine Latin characters. A CJK character
// counts as two and may end a line anywhere, except before closing punctuation.
func wrapWords(s string, perLine int) []string {
	var lines []string
	var line string
	cost := func(t string) int { return int(ems(t, .5)*2 + .5) }
	for _, tok := range tokens(s) {
		join := tok.space && line != ""
		add := tok.text
		if join {
			add = " " + add
		}
		if line != "" && cost(line)+cost(add) > perLine {
			lines = append(lines, line)
			line, add = "", tok.text
		}
		line += add
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

type token struct {
	text  string
	space bool // a space comes before it
}

// tokens splits text into words, and CJK text into characters with closing
// punctuation kept on the character before it.
func tokens(s string) []token {
	var out []token
	var word []rune
	space := false
	flush := func() {
		if len(word) > 0 {
			out = append(out, token{string(word), space})
			word, space = nil, false
		}
	}
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			flush()
			space = true
		case wide(r) && strings.ContainsRune("、。，．）」』！？：；", r) && len(out)+len(word) > 0:
			if len(word) > 0 {
				word = append(word, r)
			} else {
				out[len(out)-1].text += string(r)
			}
		case wide(r):
			flush()
			out = append(out, token{string(r), space})
			space = false
		default:
			word = append(word, r)
		}
	}
	flush()
	return out
}

func commaInt(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// short writes big numbers the way people say them: 218,694,978 is "219M".
func short(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1e7:
		return fmt.Sprintf("%.0fM", float64(n)/1e6)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6) // 1.4M, not 1M
	case n >= 1e4:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	}
	return commaInt(int(n))
}

func monthName(i int) string {
	return [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}[i]
}
