package render

import (
	"fmt"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Card size: X's large summary card.
const cardW, cardH = 1200, 675

// Cover draws the X card, sheet 0: the year's prompts, a line on everything else, and
// the plumbing chart in miniature. It is the image a share carries.
func Cover(st *scan.Stats, o Opts) string {
	s := newSheetSized("cover", o, cardW, cardH)
	const split = 640 // left column ends, chart begins
	s.lockup(margin, 118, 36, st.Year)
	// The number and what it counts sit on one baseline: "4,955 prompts".
	n := commaInt(st.Prompts)
	size := heroFit(n, split-margin-24)
	s.f(`<text x="%d" y="%d" class="display hero" font-size="%d" font-weight="900">%s<tspan class="display" font-size="%d" font-weight="700" dx="%d">prompts</tspan></text>`,
		margin-4, 316, size, n, 46, 14)

	// The rest of the year as a row of facts, each number over its label.
	type item struct{ value, label string }
	facts := []item{{commaInt(st.Commits), "commits"}, {fmt.Sprint(st.ReposStarted), "new " + noun(st.ReposStarted, "repo")}}
	switch n := len(st.Machines); {
	case n > 1:
		facts = append(facts, item{fmt.Sprint(n), "machines"})
	case st.Exploded.DiskTotal > 0:
		facts = append(facts, item{gigabytes(st.Exploded.DiskFree) + " GB", "disk left"})
	}
	colW := (split - margin) / 3
	for i, f := range facts {
		x := margin + i*colW
		s.text(x, 410, 54, "display", 900, f.value)
		s.text(x, 440, 20, "body", 400, f.label)
	}

	s.monthChart(st.Calendar(), split+40, cardW-margin, 150, cardH-frame-stripH-60, 22)
	s.chartKey(split+40, 108, rebuiltAny(st))
	return s.close(st, o, "builderwrapped.com")
}

// chartKey names the cover chart's marks in one line above it: bars are commits, the
// line is prompts, and hatched bars are months rebuilt without agent logs.
func (s *sheet) chartKey(x, y int, rebuilt bool) {
	s.rect(x, y-14, 16, 16, s.ink, 0)
	s.text(x+24, y, 18, "body", 400, "commits")
	x += 118
	s.f(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="4"/>`, x, y-6, x+22, y-6, s.accent)
	s.text(x+30, y, 18, "body", 400, "prompts")
	if rebuilt {
		x += 120
		s.rect(x, y-14, 16, 16, "url(#hatch)", 2)
		s.text(x+24, y, 18, "body", 400, "rebuilt month")
	}
}

// rebuiltAny reports whether any month had to be rebuilt from the prompt log, git and
// shell because its agent logs were gone.
func rebuiltAny(st *scan.Stats) bool {
	for _, m := range st.Calendar() {
		if m.Confidence == scan.Rebuilt {
			return true
		}
	}
	return false
}

// noun is word, plural when n isn't 1.
func noun(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// heroFit picks the hero number's size so the number and the word after it fit width.
// Big Shoulders Black digits run about 0.4em wide and a comma about 0.2em; "prompts" at
// 46px is about 150px.
func heroFit(n string, width int) int {
	em := 0.0
	for _, r := range n {
		if r == ',' {
			em += .2
		} else {
			em += .4
		}
	}
	size := int(float64(width-14-150) / em)
	return min(size, 200)
}
