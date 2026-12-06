package render

import (
	"fmt"
	"html"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Exploded draws sheet 4, the incident report: the disk on wrap day, what was left
// behind, what went wrong, and a site inspector's verdict worked out from the numbers.
func Exploded(st *scan.Stats, o Opts) string {
	s := newSheet("exploded", o)
	w := st.Exploded
	h := heroText{label: storyLine(st, "exploded"), color: s.accent}
	if w.DiskTotal > 0 {
		h.number, h.unit = gigabytes(w.DiskFree), "GB"
		h.caption = fmt.Sprintf("left on a %s GB disk on wrap day", gigabytes(w.DiskTotal))
		if len(st.Machines) > 1 {
			h.caption = fmt.Sprintf("left on the fullest disk, the %s's %s GB, on wrap day", w.DiskMachine, gigabytes(w.DiskTotal))
		}
	} else {
		h.number, h.caption = fmt.Sprint(w.RiskyCommands), "risky commands this year"
	}
	top := s.hero(h)
	s.hazardTape(top - 20)

	s.factGrid(top+140, 3, []fact{
		{commaInt(st.ReposStarted - st.ReposAlive), "of " + plural(st.ReposStarted, "new repo") + " quiet for 30 days"},
		{commaInt(w.RiskyCommands), "rm -rf, reset --hard and force pushes"},
		{commaInt(w.UsageLimits), "usage limits hit"},
		{commaInt(w.Vented), "prompts where you vented"},
		{commaInt(afterMidnight(st)), "prompts typed after midnight"},
		{commaInt(w.NodeModules), "repos still carrying node_modules"},
	})
	// The verdict sits a fixed distance above the title strip, so a two-line caption
	// or two-line labels can never push the trade names into the strip.
	s.verdict(st, H-frame-stripH-62)
	return s.close(st, o, "shell history, git, agent logs and the disk")
}

// verdict writes the inspector's line, then every trade in rule order with this
// year's in the accent, so a first-time reader sees it is one of a set.
// Each line is one text run, so the browser spaces the parts and nothing is measured here.
func (s *sheet) verdict(st *scan.Stats, y int) {
	e := html.EscapeString
	t := tradeFor(st)
	s.f(`<text x="%d" y="%d" class="body" font-size="26"><tspan opacity=".8">Site inspector's verdict:</tspan><tspan dx="14" class="display" font-size="34" font-weight="700" fill="%s">%s</tspan><tspan dx="14" opacity=".8">%s</tspan></text>`,
		margin, y, s.accent, e(t.name), e(t.why(st)))

	s.f(`<text x="%d" y="%d" class="body" font-size="19" font-weight="600">`, margin, y+40)
	for i, other := range trades {
		dx, attrs := 26, `opacity=".55"`
		if i == 0 {
			dx = 0
		}
		if other.name == t.name {
			attrs = `fill="` + s.accent + `"`
		}
		s.f(`<tspan dx="%d" %s>%s</tspan>`, dx, attrs, e(other.name))
	}
	s.WriteString(`</text>`)
}

// hazardTape lays a strip of caution tape across the sheet, slightly askew, running
// past the frame on both sides. Caution tape is yellow and black on any stock.
func (s *sheet) hazardTape(y int) {
	s.f(`<defs><pattern id="tape" width="60" height="60" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="30" height="60" fill="%s"/><rect x="30" width="30" height="60" fill="%s"/></pattern></defs>`, yellow, navy)
	// The tilt sits on a group: the unrolling animation owns the rect's own transform.
	s.f(`<g transform="rotate(-4 %d %d)"><rect class="grow" x="-40" y="%d" width="%d" height="54" fill="url(#tape)"/></g>`, s.w/2, y+27, y, s.w+80)
}

// factGrid writes figures cols to a row, each with a label of up to two lines, and
// returns the y below the last row.
func (s *sheet) factGrid(top, cols int, fs []fact) (bottom int) {
	const size, labelSize, rowH = 72, 22, 130
	colW := (W - 2*margin) / cols
	for i, f := range fs {
		x, y := margin+(i%cols)*colW, top+(i/cols)*rowH
		s.text(x, y, size, "display", 900, f.value, `fill="`+s.accent+`"`)
		bottom = max(bottom, s.wrap(x, y+36, labelSize, "body", 400, f.label, (colW-20)*19/(labelSize*10)))
	}
	return bottom
}

// trade is a builder's role on site. The year gets the first trade whose rule it fits;
// rule says the same thing in words, for the receipt.
type trade struct {
	name, rule string
	fits       func(*scan.Stats) bool
	why        func(*scan.Stats) string
}

var trades = []trade{
	{"Demolition crew", "40 or more rm -rf, reset --hard or force pushes",
		func(st *scan.Stats) bool { return st.Exploded.RiskyCommands >= 40 },
		func(st *scan.Stats) string { return "for " + commaInt(st.Exploded.RiskyCommands) + " teardowns" }},
	{"Scaffolder", "20 or more new repos, most of them quiet for a month",
		func(st *scan.Stats) bool {
			return st.ReposStarted >= 20 && (st.ReposStarted-st.ReposAlive)*10 >= st.ReposStarted*6
		},
		func(st *scan.Stats) string { return "for raising more frames than it finished" }},
	{"Night-shift welder", "40% or more of prompts between 10pm and 4am",
		func(st *scan.Stats) bool { return nightShare(st) >= .4 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for %.0f%% of prompts after 10pm", nightShare(st)*100)
		}},
	{"Site foreman", "3 or more coding harnesses",
		func(st *scan.Stats) bool { return len(st.Harnesses) >= 3 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for running %d harnesses on one site", len(st.Harnesses))
		}},
	{"Bricklayer", "a streak of 30 days or more",
		func(st *scan.Stats) bool { return st.LongestStreak >= 30 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for a course a day, %d days straight", st.LongestStreak)
		}},
	{"Apprentice", "everyone else: the first year on site",
		func(*scan.Stats) bool { return true },
		func(*scan.Stats) string { return "for a first year on site" }},
}

func tradeFor(st *scan.Stats) trade {
	for _, t := range trades {
		if t.fits(st) {
			return t
		}
	}
	return trades[len(trades)-1]
}

// nightShare is the part of the year's prompts typed between 10pm and 4am.
func nightShare(st *scan.Stats) float64 {
	night, all := 0, 0
	for h, n := range st.HourCounts {
		all += n
		if h >= 22 || h < 4 {
			night += n
		}
	}
	if all == 0 {
		return 0
	}
	return float64(night) / float64(all)
}

// afterMidnight counts prompts typed between midnight and 4am.
func afterMidnight(st *scan.Stats) (n int) {
	for _, c := range st.HourCounts[:4] {
		n += c
	}
	return n
}

// gigabytes writes a byte count in decimal GB the way disks are sold: 1 decimal under 100.
func gigabytes(b uint64) string {
	g := float64(b) / 1e9
	if g < 100 {
		return fmt.Sprintf("%.1f", g)
	}
	return fmt.Sprintf("%.0f", g)
}
