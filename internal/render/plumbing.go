// Package render draws the sheets as self-contained SVG and wraps them in an offline HTML story.
package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Opts are the presentation choices that are not in the stats.
type Opts struct {
	Handle string // shown in the title strip, e.g. "@_cloudranger"
	// EmbedFonts inlines the fonts into each SVG, for sheets used on their own
	// (README, wall). The story inlines them once in its <head> instead.
	EmbedFonts bool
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
)

var monthLetters = [12]string{"J", "F", "M", "A", "M", "J", "J", "A", "S", "O", "N", "D"}

// Plumbing draws sheet 3: commits by month, measured months solid and rebuilt months
// hatched, with prompts as a stepped yellow pipe running over the bars.
func Plumbing(st *scan.Stats, o Opts) string {
	cal := st.Calendar()
	var commits, prompts [12]int
	for i, m := range cal {
		commits[i], prompts[i] = m.Commits, m.Prompts
	}

	var b strings.Builder
	open(&b, "plumbing", cyanotype, chalk, o.EmbedFonts)
	grid(&b)
	frameAndTicks(&b, chalk)

	caption := "commits this year"
	if first := firstNonZero(commits[:]); first >= 0 {
		caption = fmt.Sprintf("commits since %s, across %d new repos", monthName(first), st.ReposStarted)
	}
	cTop := hero(&b, "The plumbing", commaInt(st.Commits), caption)

	// Chart area.
	const cx0, cx1, cBase = margin, W - margin, 1030
	cw := float64(cx1-cx0) / 12
	maxC := maxOf(commits[:])
	b.WriteString(`<g class="bars">`)
	for i := 0; i < 12; i++ {
		x := float64(cx0) + float64(i)*cw + cw*.18
		w := cw * .64
		if commits[i] > 0 && maxC > 0 {
			h := float64(commits[i]) / float64(maxC) * float64(cBase-cTop-20)
			fill := chalk
			if cal[i].Confidence != scan.Measured {
				fill = "url(#hatch)"
			}
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="%s" stroke-width="3"><title>%s: %d commits (%s)</title></rect>`,
				x, float64(cBase)-h, w, h, fill, chalk, monthName(i), commits[i], confLabel(cal[i].Confidence))
		}
		text(&b, int(x+w/2), cBase+42, 30, "display", 700, chalk, monthLetters[i], `text-anchor="middle"`)
	}
	b.WriteString(`</g>`)
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="3"/>`, cx0, cBase, cx1, cBase, chalk)

	// Prompts as a stepped pipe.
	if maxP := maxOf(prompts[:]); maxP > 0 {
		// The pipe is all horizontal and vertical runs, so its length is exact;
		// the draw-on animation needs it (browsers ignore pathLength for CSS dashes).
		var d strings.Builder
		var length, py float64
		for i := 0; i < 12; i++ {
			x := float64(cx0) + float64(i)*cw + cw/2
			y := float64(cBase) - float64(prompts[i])/float64(maxP)*float64(cBase-cTop-20)
			if i == 0 {
				fmt.Fprintf(&d, "M%.1f %.1f", x, y)
			} else {
				fmt.Fprintf(&d, " H%.1f V%.1f H%.1f", x-cw/2, y, x)
				length += cw + abs(y-py)
			}
			py = y
		}
		fmt.Fprintf(&b, `<path class="line" style="--len:%.0f" d="%s" fill="none" stroke="%s" stroke-width="7" stroke-linejoin="miter"/>`, length+1, d.String(), yellow)
	}

	// Legend.
	ly := 1105
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="30" height="22" fill="%s" stroke="%s" stroke-width="2"/>`, margin, ly-18, chalk, chalk)
	text(&b, margin+42, ly, 25, "body", 400, chalk, "measured")
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="30" height="22" fill="url(#hatch)" stroke="%s" stroke-width="2"/>`, margin+190, ly-18, chalk)
	text(&b, margin+232, ly, 25, "body", 400, chalk, "rebuilt: transcripts deleted")
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="6"/>`, margin+590, ly-7, margin+630, ly-7, yellow)
	text(&b, margin+642, ly, 25, "body", 400, chalk, "prompts")

	titleStrip(&b, o, chalk, "3 of 4", "rebuilt from prompt log, git and shell history")
	b.WriteString(`</svg>`)
	return b.String()
}

// open writes the root element, shared defs and the sheet's one animation.
// The animation runs by default (so the SVG animates in a README); the story
// adds class "wait" and removes it when the sheet scrolls into view.
func open(b *strings.Builder, id, bg, ink string, embedFonts bool) {
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" class="sheet sheet-%s" role="img" aria-label="builderwrapped: %s">`, W, H, W, H, id, id)
	b.WriteString("<style>\n")
	if embedFonts {
		b.WriteString(FontFaceCSS())
	}
	fmt.Fprintf(b, `.display{font-family:"Big Shoulders Display","Arial Narrow","Roboto Condensed",sans-serif;letter-spacing:-.02em}
.hero{letter-spacing:-.03em}
.body{font-family:"Instrument Sans",system-ui,-apple-system,"Segoe UI",sans-serif}
.line{stroke-dasharray:var(--len);stroke-dashoffset:var(--len);animation:draw 1.6s cubic-bezier(.6,0,.2,1) .2s forwards}
.wait .line{animation:none}
@keyframes draw{to{stroke-dashoffset:0}}
@media (prefers-reduced-motion:reduce){.line{animation:none;stroke-dashoffset:0}}
</style>`)
	fmt.Fprintf(b, `<defs><pattern id="hatch" width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="10" stroke="%s" stroke-width="3"/></pattern>`, ink)
	fmt.Fprintf(b, `<pattern id="grid" width="32" height="32" patternUnits="userSpaceOnUse"><path d="M32 0H0V32" fill="none" stroke="%s" stroke-opacity=".12" stroke-width="1"/></pattern></defs>`, ink)
	fmt.Fprintf(b, `<rect width="%d" height="%d" fill="%s"/>`, W, H, bg)
}

func grid(b *strings.Builder) {
	fmt.Fprintf(b, `<rect width="%d" height="%d" fill="url(#grid)"/>`, W, H)
}

func frameAndTicks(b *strings.Builder, ink string) {
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" fill="none" stroke="%s" stroke-width="2"/>`, frame, frame, W-2*frame, H-2*frame, ink)
	for _, c := range [][2]int{{31, 31}, {W - 31, 31}, {31, H - 31}, {W - 31, H - 31}} {
		fmt.Fprintf(b, `<path d="M%d %dv32M%d %dh32" stroke="%s" stroke-width="2"/>`, c[0], c[1]-16, c[0]-16, c[1], ink)
	}
}

// titleStrip is the signature element: a full-width strip along the bottom frame.
func titleStrip(b *strings.Builder, o Opts, ink, sheet, source string) {
	y0 := H - frame - stripH
	x0, x1 := frame, W-frame
	ratios := []float64{1.45, 1.55, 1.8, .75, .75}
	var total float64
	for _, r := range ratios {
		total += r
	}
	fmt.Fprintf(b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="2"/>`, x0, y0, x1, y0, ink)
	x := float64(x0)
	cols := make([]float64, len(ratios))
	for i, r := range ratios {
		cols[i] = x
		x += r / total * float64(x1-x0)
		if i < len(ratios)-1 {
			fmt.Fprintf(b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="%s" stroke-width="2"/>`, x, y0, x, H-frame, ink)
		}
	}
	pad := 18
	mid := y0 + stripH/2
	handle := o.Handle
	if handle == "" {
		handle = "builder"
	}
	text(b, int(cols[0])+pad, mid+4, 38, "display", 700, ink, handle)
	text(b, int(cols[0])+pad, mid+34, 20, "body", 400, ink, "Builder wrapped 2026")
	label(b, int(cols[1])+pad, mid-22, ink, "Harnesses")
	wrapText(b, int(cols[1])+pad, mid+8, 21, ink, "Claude Code, OpenCode, Codex", 18)
	label(b, int(cols[2])+pad, mid-22, ink, "Source")
	wrapText(b, int(cols[2])+pad, mid+8, 21, ink, source, 30)
	label(b, int(cols[3])+pad, mid-22, ink, "Sheet")
	text(b, int(cols[3])+pad, mid+22, 36, "display", 700, ink, sheet)
	label(b, int(cols[4])+pad, mid-22, ink, "Scale")
	text(b, int(cols[4])+pad, mid+22, 36, "display", 700, ink, "1 : 1 yr")
}

func label(b *strings.Builder, x, y int, ink, s string) {
	text(b, x, y, 17, "body", 400, ink, s, `opacity=".75"`)
}

func wrapText(b *strings.Builder, x, y, size int, ink, s string, max int) {
	var line string
	for _, w := range strings.Fields(s) {
		if len(line)+len(w)+1 > max && line != "" {
			text(b, x, y, size, "body", 400, ink, line)
			y += size + 5
			line = w
			continue
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		text(b, x, y, size, "body", 400, ink, line)
	}
}

func text(b *strings.Builder, x, y, size int, family string, weight int, fill, s string, extra ...string) {
	fmt.Fprintf(b, `<text x="%d" y="%d" class="%s" font-size="%d" font-weight="%d" fill="%s" %s>%s</text>`,
		x, y, family, size, weight, fill, strings.Join(extra, " "), html.EscapeString(s))
}

func commaInt(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func maxOf(xs []int) (m int) {
	for _, x := range xs {
		if x > m {
			m = x
		}
	}
	return
}

// hero writes the sheet's act label, its big number and a caption, spaced from the
// number's size so the comma's tail never reaches the caption. It returns the y
// where the sheet's content can start.
func hero(b *strings.Builder, label, number, caption string) (contentTop int) {
	const labelY, numberSize, captionSize = 160, 335, 39
	numberY := labelY + numberSize*9/10              // cap height of Big Shoulders is ~0.8em
	captionY := numberY + numberSize/5 + captionSize // clear the comma's descender
	text(b, margin, labelY, 45, "display", 700, chalk, label)
	text(b, margin-6, numberY, numberSize, "display hero", 900, chalk, number)
	text(b, margin, captionY, captionSize, "body", 400, chalk, caption)
	return captionY + 70
}

func firstNonZero(xs []int) int {
	for i, x := range xs {
		if x > 0 {
			return i
		}
	}
	return -1
}

func monthName(i int) string {
	return [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}[i]
}

func confLabel(c scan.Confidence) string {
	if c == scan.Measured {
		return "measured"
	}
	return "rebuilt from activity"
}
