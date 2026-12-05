package render

import (
	"fmt"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

var navyPaper = paper{navy, chalk, false}

// Exploded draws sheet 4, the incident report: the disk on wrap day, what was left
// behind, what was risky, and a site inspector's verdict worked out from the numbers.
func Exploded(st *scan.Stats, o Opts) string {
	s := newSheet("exploded", navyPaper, o)
	w := st.Exploded
	h := heroText{label: "What exploded", color: hivis}
	if w.DiskTotal > 0 {
		h.number, h.unit = gigabytes(w.DiskFree), "GB"
		h.caption = fmt.Sprintf("left on a %s GB disk on wrap day", gigabytes(w.DiskTotal))
	} else {
		h.number, h.caption = fmt.Sprint(w.RiskyCommands), "risky commands this year"
	}
	top := s.hero(h)
	s.hazardTape(top - 20)

	quiet := st.ReposStarted - st.ReposAlive
	below := s.factGrid(top+185, []fact{
		{fmt.Sprint(quiet), fmt.Sprintf("of %d new repos had no commits in 30 days", st.ReposStarted)},
		{fmt.Sprint(w.RiskyCommands), "rm -rf, reset --hard and force pushes, by you and your agents"},
		{fmt.Sprint(w.UsageLimits), "times a harness hit its usage limit"},
		{fmt.Sprint(w.NodeModules), "repos still carrying node_modules"},
	})

	t := verdict(st)
	y := below + 30
	const lead = "Site inspector's verdict:"
	nameX := margin + len(lead)*26*42/100 + 16 // Instrument Sans: ~0.42em a character
	s.text(margin, y, 26, "body", 400, lead, `opacity=".8"`)
	s.text(nameX, y, 34, "display", 700, t.name, `fill="`+hivis+`"`)
	s.text(nameX+len(t.name)*34*36/100+16, y, 26, "body", 400, t.why(st), `opacity=".8"`)
	return s.close(st, o, "shell history, git, agent logs and the disk")
}

// hazardTape lays a strip of caution tape across the sheet, slightly askew.
func (s *sheet) hazardTape(y int) {
	s.f(`<defs><pattern id="tape" width="60" height="60" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="30" height="60" fill="%s"/><rect x="30" width="30" height="60" fill="%s"/></pattern></defs>`, yellow, navy)
	// The tilt sits on a group: the unrolling animation owns the rect's own transform.
	s.f(`<g transform="rotate(-4 %d %d)"><rect class="grow" x="-40" y="%d" width="%d" height="54" fill="url(#tape)"/></g>`, W/2, y+27, y, W+80)
}

// factGrid writes figures two to a row, each with a label of up to two lines, and
// returns the y below the last row.
func (s *sheet) factGrid(top int, fs []fact) (bottom int) {
	const size, rowH = 84, 160
	colW := (W - 2*margin) / 2
	for i, f := range fs {
		x, y := margin+(i%2)*colW, top+(i/2)*rowH
		s.text(x, y, size, "display", 900, f.value, `fill="`+hivis+`"`)
		bottom = max(bottom, s.wrap(x, y+38, 24, "body", 400, f.label, colW*19/(24*10)))
	}
	return bottom
}

// trade is a builder's role on site, chosen by the first rule the year matches.
type trade struct {
	name string
	fits func(*scan.Stats) bool
	why  func(*scan.Stats) string
}

var trades = []trade{
	{"Demolition crew",
		func(st *scan.Stats) bool { return st.Exploded.RiskyCommands >= 40 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for %d teardowns", st.Exploded.RiskyCommands)
		}},
	{"Scaffolder",
		func(st *scan.Stats) bool {
			return st.ReposStarted >= 20 && (st.ReposStarted-st.ReposAlive)*10 >= st.ReposStarted*6
		},
		func(st *scan.Stats) string { return "for raising more frames than it finished" }},
	{"Night-shift welder",
		func(st *scan.Stats) bool { return nightShare(st) >= .4 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for %.0f%% of prompts after 10pm", nightShare(st)*100)
		}},
	{"Site foreman",
		func(st *scan.Stats) bool { return len(st.Harnesses) >= 3 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for running %d harnesses on one site", len(st.Harnesses))
		}},
	{"Bricklayer",
		func(st *scan.Stats) bool { return st.LongestStreak >= 30 },
		func(st *scan.Stats) string {
			return fmt.Sprintf("for a course a day, %d days straight", st.LongestStreak)
		}},
	{"Apprentice",
		func(*scan.Stats) bool { return true },
		func(*scan.Stats) string { return "for a first year on site" }},
}

func verdict(st *scan.Stats) trade {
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

// gigabytes writes a byte count in decimal GB the way disks are sold: 1 decimal under 100.
func gigabytes(b uint64) string {
	g := float64(b) / 1e9
	if g < 100 {
		return fmt.Sprintf("%.1f", g)
	}
	return fmt.Sprintf("%.0f", g)
}
