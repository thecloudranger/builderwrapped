package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Plumbing draws sheet 3: commits by month, measured months solid and rebuilt months
// hatched, with prompts as a stepped yellow pipe running over the bars.
func Plumbing(st *scan.Stats, o Opts) string {
	cal := st.Calendar()
	s := newSheet("plumbing", o)
	l := s.loc
	caption := l.t("plumbing.caption_none")
	if first := firstNonZero(column(cal, func(m scan.Month) int { return m.Commits })); first >= 0 {
		caption = l.n("plumbing.caption", st.ReposStarted, l.list("months.long", first), st.ReposStarted)
	}
	top := s.hero(heroText{label: storyLine(s.loc, st, "plumbing"), number: commaInt(st.Commits), caption: caption})

	s.monthChart(cal, margin, W-margin, top+20, 1030, 30)

	// Legend: each key flows after the one before, so longer words push the rest along.
	const ly = 1105
	x := margin
	label := func(text string) {
		s.text(x+42, ly, 25, "body", 400, text)
		x += 42 + int(ems(text, .53)*25) + 40
	}
	s.rect(x, ly-18, 30, 22, s.ink, 2)
	label(l.t("plumbing.measured"))
	s.rect(x, ly-18, 30, 22, "url(#hatch)", 2)
	label(l.t("plumbing.rebuilt"))
	s.f(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="6"/>`, x, ly-7, x+40, ly-7, s.accent)
	label(l.t("plumbing.prompts"))

	return s.close(st, o, l.t("source.plumbing"))
}

// monthChart draws commits as one bar per month between x0 and x1, from top down to
// base, measured months solid and rebuilt months hatched, with prompts as a stepped
// pipe over the bars and month letters at labelSize under the baseline.
func (s *sheet) monthChart(cal [12]scan.Month, x0, x1, top, base, labelSize int) {
	commits := column(cal, func(m scan.Month) int { return m.Commits })
	prompts := column(cal, func(m scan.Month) int { return m.Prompts })
	cw := float64(x1-x0) / 12
	height := func(v, max int) float64 { return float64(v) / float64(max) * float64(base-top) }

	maxC := maxOf(commits)
	s.WriteString(`<g class="bars">`)
	for i, m := range cal {
		x := float64(x0) + float64(i)*cw + cw*.18
		w := cw * .64
		if m.Commits > 0 {
			h := height(m.Commits, maxC)
			fill := s.ink
			if m.Confidence != scan.Measured {
				fill = "url(#hatch)"
			}
			s.f(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="%s" stroke-width="3"><title>%s</title></rect>`,
				x, float64(base)-h, w, h, fill, s.ink, html.EscapeString(s.loc.t("plumbing.tooltip", s.loc.list("months.long", i), m.Commits, s.loc.t("conf."+string(m.Confidence)))))
		}
		letter := s.loc.list("months.letters", i)
		s.text(int(x+w/2), base+labelSize*7/5, fitBold(letter, int(cw)-4, labelSize), "display", 700, letter, `text-anchor="middle"`)
	}
	s.WriteString(`</g>`)
	s.line(x0, base, x1, base, 3)

	// Prompts as a stepped pipe. It is all horizontal and vertical runs, so its length
	// is exact; the draw-on animation needs it (browsers ignore pathLength for CSS dashes).
	if maxP := maxOf(prompts); maxP > 0 {
		var d strings.Builder
		var length, py float64
		for i, p := range prompts {
			x := float64(x0) + float64(i)*cw + cw/2
			y := float64(base) - height(p, maxP)
			if i == 0 {
				fmt.Fprintf(&d, "M%.1f %.1f", x, y)
			} else {
				fmt.Fprintf(&d, " H%.1f V%.1f H%.1f", x-cw/2, y, x)
				length += cw + abs(y-py)
			}
			py = y
		}
		s.f(`<path class="line" style="--len:%.0f" d="%s" fill="none" stroke="%s" stroke-width="%d" stroke-linejoin="miter"/>`, length+1, d.String(), s.accent, max(labelSize/4, 4))
	}
}

// column picks one figure from each month.
func column(cal [12]scan.Month, f func(scan.Month) int) []int {
	out := make([]int, 12)
	for i, m := range cal {
		out[i] = f(m)
	}
	return out
}

func firstNonZero(xs []int) int {
	for i, x := range xs {
		if x > 0 {
			return i
		}
	}
	return -1
}

func maxOf(xs []int) (m int) {
	for _, x := range xs {
		m = max(m, x)
	}
	return
}

func abs[T int | float64](f T) T {
	if f < 0 {
		return -f
	}
	return f
}
