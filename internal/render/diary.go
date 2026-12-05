package render

import (
	"fmt"
	"html"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Diary draws sheet 2: every day of the year as a cell, darker for busier days, with
// the longest streak lit in hi-vis and called out underneath.
func Diary(st *scan.Stats, o Opts) string {
	s := newSheet("diary", whiteprint, o)
	s.text(margin, 160, 45, "display", 700, "Site diary")
	if st.ActiveDays > 0 {
		s.text(margin, 275, 100, "display", 700, "You built on")
		s.f(`<text x="%d" y="%d" class="display" font-size="100" font-weight="700"><tspan font-size="128" font-weight="900">%d</tspan> days this year.</text>`,
			margin, 392, st.ActiveDays)
	} else {
		s.text(margin, 275, 100, "display", 700, "No build days")
		s.text(margin, 392, 100, "display", 700, "found yet.")
	}

	end := s.calendar(st, 450)
	if st.LongestStreak > 1 {
		s.streak(st, end)
	}
	return s.close(st, o, 2, "a day counts if you prompted, committed or started a harness")
}

// Calendar geometry: six months to a row, weeks as columns starting on Monday.
const (
	cell, cellGap = 20, 4
	monthW        = 6*(cell+cellGap) - cellGap // a month spans at most six weeks
	monthLabel    = 34
	monthRowH     = monthLabel + 7*(cell+cellGap) + 36
)

// calendar draws the year from y and returns the streak's last cell, where its
// callout leader starts.
func (s *sheet) calendar(st *scan.Stats, y int) (streakEnd [2]int) {
	monthGap := (W - 2*margin - 6*monthW) / 5
	jan1 := time.Date(st.Year, 1, 1, 0, 0, 0, 0, time.UTC)
	for mi := 0; mi < 12; mi++ {
		mx := margin + (mi%6)*(monthW+monthGap)
		my := y + (mi/6)*monthRowH
		first := time.Date(st.Year, time.Month(mi+1), 1, 0, 0, 0, 0, time.UTC)
		s.text(mx, my+22, 26, "display", 700, first.Format("Jan"))
		lead := (int(first.Weekday()) + 6) % 7 // Monday first
		for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
			slot := lead + d.Day() - 1
			cx := mx + (slot/7)*(cell+cellGap)
			cy := my + monthLabel + (slot%7)*(cell+cellGap)
			key := d.Format("2006-01-02")
			n, active := st.Days[key]
			index := int(d.Sub(jan1).Hours() / 24)
			title := fmt.Sprintf("%s: %d", d.Format("Jan 2"), n)
			switch {
			case inStreak(st, key):
				k := int(d.Sub(mustDate(st.StreakStart)).Hours() / 24)
				s.f(`<rect class="cell s" style="--n:%d;--k:%d" x="%d" y="%d" width="%d" height="%d" fill="%s"><title>%s</title></rect>`,
					index, k, cx, cy, cell, cell, hivis, html.EscapeString(title))
				if key == st.StreakEnd {
					streakEnd = [2]int{cx + cell/2, cy + cell}
				}
			case active:
				s.f(`<rect class="cell" style="--n:%d" x="%d" y="%d" width="%d" height="%d" fill-opacity="%.2f"><title>%s</title></rect>`,
					index, cx, cy, cell, cell, shade(n), html.EscapeString(title))
			default:
				s.f(`<rect class="cell" style="--n:%d" x="%d" y="%d" width="%d" height="%d" fill="none" stroke="%s" stroke-opacity=".28" stroke-width="1.5"/>`,
					index, cx+1, cy+1, cell-2, cell-2, s.ink)
			}
		}
	}
	return streakEnd
}

// shade maps a day's prompts and commits to ink strength, in four steps.
func shade(n int) float64 {
	switch {
	case n < 5:
		return .25
	case n < 25:
		return .5
	case n < 80:
		return .75
	}
	return 1
}

// streak writes the longest run of days and joins it to its last cell with a leader.
func (s *sheet) streak(st *scan.Stats, from [2]int) {
	const y = 1035
	headline := fmt.Sprintf("%d days in a row", st.LongestStreak)
	s.text(margin, y, 64, "display late", 700, headline, `fill="`+hivis+`"`)
	s.text(margin, y+40, 28, "body late", 400,
		fmt.Sprintf("from %s to %s", mustDate(st.StreakStart).Format("Jan 2"), mustDate(st.StreakEnd).Format("Jan 2")))
	if from == [2]int{} {
		return
	}
	textEnd := margin + len(headline)*64*34/100 + 20 // Big Shoulders bold: ~0.34em a character
	midY := y - 22
	length := (midY - from[1]) + abs(from[0]-textEnd)
	s.f(`<path class="line" style="--len:%d;animation-delay:2.2s" d="M%d %dV%dH%d" fill="none" stroke="%s" stroke-width="3"/>`,
		length+1, from[0], from[1], midY, textEnd, hivis)
	s.f(`<circle class="late" style="animation-delay:2.2s" cx="%d" cy="%d" r="6" fill="%s"/>`, from[0], from[1], hivis)
}

func inStreak(st *scan.Stats, day string) bool {
	return st.LongestStreak > 1 && day >= st.StreakStart && day <= st.StreakEnd
}

func mustDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}
