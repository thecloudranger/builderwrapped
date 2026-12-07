package render

import (
	"fmt"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Exploded draws sheet 4, the incident report: the disk on wrap day, what was left
// behind, what went wrong, and a site inspector's verdict worked out from the numbers.
func Exploded(st *scan.Stats, o Opts) string {
	s := newSheet("exploded", o)
	w := st.Exploded
	l := s.loc
	h := heroText{label: storyLine(l, st, "exploded"), color: s.accent}
	if w.DiskTotal > 0 {
		h.number, h.unit = gigabytes(w.DiskFree), "GB"
		h.caption = l.t("exploded.disk", gigabytes(w.DiskTotal))
		if len(st.Machines) > 1 {
			h.caption = l.t("exploded.disk_many", w.DiskMachine, gigabytes(w.DiskTotal))
		}
	} else {
		h.number, h.caption = commaInt(w.RiskyCommands), l.t("exploded.risky_hero")
	}
	top := s.hero(h)
	s.hazardTape(top - 20)

	s.factGrid(top+140, 3, map[int][]string{1: {"rm -rf", "reset --hard", "push --force"}}, []fact{
		{commaInt(st.ReposStarted - st.ReposAlive), l.n("exploded.quiet", st.ReposStarted, commaInt(st.ReposStarted))},
		{commaInt(w.RiskyCommands), ""}, // labelled with the commands themselves, below
		{commaInt(w.UsageLimits), l.n("exploded.limits", w.UsageLimits)},
		{commaInt(w.Vented), l.n("exploded.vented", w.Vented)},
		{commaInt(afterMidnight(st)), l.n("exploded.midnight", afterMidnight(st))},
		{commaInt(w.NodeModules), l.n("exploded.node_modules", w.NodeModules)},
	})
	// The verdict sits a fixed distance above the title strip, so a two-line caption
	// or two-line labels can never push the trade names into the strip.
	s.verdict(st, H-frame-stripH-62)
	return s.close(st, o, l.t("source.exploded"))
}

// verdict writes the inspector's line, then every trade in rule order with this
// year's in the accent, so a first-time reader sees it is one of a set.
// Each line is one text run, so the browser spaces the parts and nothing is measured here.
func (s *sheet) verdict(st *scan.Stats, y int) {
	// Each part is its own text, placed from measured widths, so right-to-left words
	// can't reorder the parts.
	l := s.loc
	t := tradeFor(st)
	lead, name, why := l.t("exploded.verdict"), l.t("trade."+t.id), l.t("trade."+t.id+".why", t.arg(st))
	// Right-to-left locales run the line from the right edge leftward.
	x, dir, edge := margin, 1, ""
	if l.rtl() {
		x, dir, edge = W-margin, -1, `text-anchor="end"`
	}
	put := func(str string, size int, font string, weight int, em float64, gap int, attrs string) {
		s.text(x, y, size, font, weight, str, attrs, edge)
		x += dir * (int(ems(str, em)*float64(size)) + gap)
	}
	put(lead, 26, "body", 400, .53, 14, `opacity=".8"`)
	put(name, 34, "display", 700, .4, 14, `fill="`+s.accent+`"`)
	put(why, 26, "body", 400, .53, 0, `opacity=".8"`)

	x, y = margin, y+40
	if l.rtl() {
		x = W - margin
	}
	// The row of trades is set as large as fits the line, up to 19px.
	size, total := 19, 0.0
	for _, other := range trades {
		total += ems(l.t("trade."+other.id), .5)*19 + 26
	}
	if limit := float64(W - 2*margin); total > limit {
		size = int(19 * limit / total)
	}
	for _, other := range trades {
		attrs := `opacity=".55"`
		if other.id == t.id {
			attrs = `fill="` + s.accent + `"`
		}
		put(l.t("trade."+other.id), size, "body", 600, .5, size*26/19, attrs)
	}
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
// chips maps a fact's index to commands that stand in for its label.
func (s *sheet) factGrid(top, cols int, chips map[int][]string, fs []fact) (bottom int) {
	const size, labelSize, rowH = 72, 22, 130
	colW := (W - 2*margin) / cols
	y := top
	for i, f := range fs {
		if i > 0 && i%cols == 0 {
			// The next row starts below the deepest label of this one, so a two-line
			// label never runs into the figures under it.
			y = max(y+rowH, bottom+62)
		}
		x := margin + (i%cols)*colW
		s.text(x, y, size, "display", 900, f.value, `fill="`+s.accent+`"`)
		if cmds := chips[i]; len(cmds) > 0 {
			bottom = max(bottom, s.chips(x, y+38, colW-20, cmds))
			continue
		}
		bottom = max(bottom, s.wrap(x, y+36, labelSize, "body", 400, f.label, (colW-20)*19/(labelSize*10)))
	}
	return bottom
}

// trade is a builder's role on site. The year gets the first trade whose rule it fits;
// rule says the same thing in words, for the receipt. On the cards the name and the
// reason come from the locale (trade.<id> and trade.<id>.why, filled with arg).
type trade struct {
	id, name, rule string
	fits           func(*scan.Stats) bool
	why            func(*scan.Stats) string
	arg            func(*scan.Stats) string
}

var trades = []trade{
	{"demolition", "Demolition crew", "40 or more rm -rf, reset --hard or force pushes",
		func(st *scan.Stats) bool { return st.Exploded.RiskyCommands >= 40 },
		func(st *scan.Stats) string { return "for " + commaInt(st.Exploded.RiskyCommands) + " teardowns" },
		func(st *scan.Stats) string { return commaInt(st.Exploded.RiskyCommands) }},
	{"scaffolder", "Scaffolder", "20 or more new repos, most of them quiet for a month",
		func(st *scan.Stats) bool {
			return st.ReposStarted >= 20 && (st.ReposStarted-st.ReposAlive)*10 >= st.ReposStarted*6
		},
		func(st *scan.Stats) string { return "for raising more frames than it finished" },
		func(*scan.Stats) string { return "" }},
	{"nightshift", "Night-shift welder", "40% or more of prompts between 10pm and 4am",
		func(st *scan.Stats) bool { return nightShare(st) >= .4 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for %.0f%% of prompts after 10pm", nightShare(st)*100)
		},
		func(st *scan.Stats) string { return fmt.Sprintf("%.0f%%", nightShare(st)*100) }},
	{"foreman", "Site foreman", "3 or more coding harnesses",
		func(st *scan.Stats) bool { return len(st.Harnesses) >= 3 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for running %d harnesses on one site", len(st.Harnesses))
		},
		func(st *scan.Stats) string { return fmt.Sprint(len(st.Harnesses)) }},
	{"bricklayer", "Bricklayer", "a streak of 30 days or more",
		func(st *scan.Stats) bool { return st.LongestStreak >= 30 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for a course a day, %d days straight", st.LongestStreak)
		},
		func(st *scan.Stats) string { return fmt.Sprint(st.LongestStreak) }},
	{"apprentice", "Apprentice", "everyone else: the first year on site",
		func(*scan.Stats) bool { return true },
		func(*scan.Stats) string { return "for a first year on site" },
		func(*scan.Stats) string { return "" }},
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
