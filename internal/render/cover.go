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
	l := s.loc
	const split = 640 // left column ends, chart begins
	s.lockup(margin, 118, 36, st.Year)
	// The number and what it counts sit on one baseline: "4,955 prompts". The word is a
	// separate text placed after the number, so right-to-left words can't jump ahead of it.
	n, word := commaInt(st.Prompts), l.n("cover.prompts", st.Prompts)
	wordW := int(ems(word, .4) * 46)
	size := heroFit(n, split-margin-24, wordW)
	s.f(`<text x="%d" y="%d" class="display hero" font-size="%d" font-weight="900">%s</text>`, margin-4, 316, size, n)
	gap := 14
	if hasRTL(word) {
		gap = 26
	}
	s.text(margin-4+int(numberEms(n)*float64(size))+gap, 316, 46, "display", 700, word)

	// The rest of the year as a row of facts, each number over its label.
	type item struct{ value, label string }
	facts := []item{{commaInt(st.Commits), l.n("cover.commits", st.Commits)}, {fmt.Sprint(st.ReposStarted), l.n("cover.new_repos", st.ReposStarted)}}
	if st.NoGit { // commits and repos weren't read, so they aren't shown as zero
		facts = []item{{commaInt(st.ActiveDays), l.t("sites.days")}}
	}
	switch n := len(st.Machines); {
	case n > 1:
		facts = append(facts, item{fmt.Sprint(n), l.t("cover.machines")})
	case st.Exploded.DiskTotal > 0:
		facts = append(facts, item{gigabytes(st.Exploded.DiskFree) + " GB", l.t("cover.disk")})
	}
	colW := (split - margin) / 3
	for i, f := range facts {
		x := margin + i*colW
		s.text(x, 410, 54, "display", 900, f.value)
		s.text(x, 440, min(20, int(float64(colW-8)/max(ems(f.label, .53), .5))), "body", 400, f.label)
	}

	s.monthChart(st.Calendar(), split+40, cardW-margin, 150, cardH-frame-stripH-60, 22)
	s.chartKey(split+40, 108, rebuiltAny(st), !st.NoGit)
	return s.close(st, o, "builderwrapped.com")
}

// chartKey names the cover chart's marks in one line above it: bars are commits, the
// line is prompts, and hatched bars are months rebuilt without agent logs.
func (s *sheet) chartKey(x, y int, rebuilt, commits bool) {
	l := s.loc
	label := func(dx int, text string) {
		s.text(x+dx, y, 18, "body", 400, text)
		x += dx + int(ems(text, .53)*18) + 26
	}
	if commits {
		s.rect(x, y-14, 16, 16, s.ink, 0)
		label(24, l.t("cover.key_commits"))
	}
	s.f(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="4"/>`, x, y-6, x+22, y-6, s.accent)
	label(30, l.t("cover.key_prompts"))
	if rebuilt {
		s.rect(x, y-14, 16, 16, "url(#hatch)", 2)
		label(24, l.t("cover.key_rebuilt"))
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

// heroFit picks the hero number's size so the number and the word after it fit width.
func heroFit(n string, width, wordW int) int {
	size := int(float64(width-14-wordW) / numberEms(n))
	return min(size, 200)
}

// blackWidths are Big Shoulders Display Black's advance widths, in ems, for the
// characters a hero number uses (from the embedded font's hmtx table).
var blackWidths = map[rune]float64{
	'0': .507, '1': .274, '2': .49, '3': .504, '4': .511, '5': .515, '6': .498, '7': .485,
	'8': .5, '9': .499, ',': .251, '.': .25, '%': .682, 'K': .496, 'M': .745, 'G': .493, 'B': .472,
	'×': .45, ' ': .22,
}

// numberEms is how wide a number runs in Big Shoulders Black with the hero's -0.03em
// letter-spacing.
func numberEms(n string) float64 {
	em := 0.0
	for _, r := range n {
		w, ok := blackWidths[r]
		if !ok {
			w = .5
		}
		em += w - .03
	}
	return em
}
