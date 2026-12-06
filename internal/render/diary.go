package render

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Diary draws sheet 2: every day of the year as a cell, darker for busier days, with
// the longest streak lit in hi-vis and called out underneath.
func Diary(st *scan.Stats, o Opts) string {
	s := newSheet("diary", o)
	l := s.loc
	x, anchor := margin, ""
	if l.rtl() {
		x, anchor = W-margin, `text-anchor="end"`
	}
	label := storyLine(l, st, "diary")
	s.text(x, 160, fitBold(label, W-2*margin, 45), "display", 700, label, anchor)
	if st.ActiveDays > 0 {
		first := l.t("diary.built_on")
		s.text(x, 275, fitBold(first, W-2*margin, 100), "display", 700, first, anchor)
		// The day count is set bigger inside its sentence, wherever the language puts it.
		before, after, _ := strings.Cut(l.n("diary.days", st.ActiveDays, "\x00"), "\x00")
		n := fmt.Sprint(st.ActiveDays)
		size := min(100, fitBold(before+n+n+after, W-2*margin, 100))
		attrs := strings.Join(s.bidi(before+after, []string{anchor}), " ")
		s.f(`<text x="%d" y="%d" class="display" font-size="%d" font-weight="700" %s>%s<tspan font-size="%d" font-weight="900">%s</tspan>%s</text>`,
			x, 392, size, attrs, html.EscapeString(before), size*128/100, n, html.EscapeString(after))
	} else {
		for i, line := range []string{l.t("diary.none1"), l.t("diary.none2")} {
			s.text(x, 275+i*117, fitBold(line, W-2*margin, 100), "display", 700, line, anchor)
		}
	}

	end := s.calendar(st, 450)
	if st.LongestStreak > 1 {
		s.streak(st, end)
	}
	return s.close(st, o, l.t("source.diary"))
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
		s.text(mx, my+22, 26, "display", 700, s.loc.list("months.short", mi))
		lead := (int(first.Weekday()) + 6) % 7 // Monday first
		for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
			slot := lead + d.Day() - 1
			cx := mx + (slot/7)*(cell+cellGap)
			cy := my + monthLabel + (slot%7)*(cell+cellGap)
			key := d.Format("2006-01-02")
			n, active := st.Days[key]
			index := int(d.Sub(jan1).Hours() / 24)
			title := fmt.Sprintf("%s: %d", s.loc.date(int(d.Month()), d.Day()), n)
			switch {
			case inStreak(st, key):
				k := int(d.Sub(mustDate(st.StreakStart)).Hours() / 24)
				s.f(`<rect class="cell s" style="--n:%d;--k:%d" x="%d" y="%d" width="%d" height="%d" fill="%s"><title>%s</title></rect>`,
					index, k, cx, cy, cell, cell, s.accent, html.EscapeString(title))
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
	l := s.loc
	headline := l.n("diary.streak", st.LongestStreak, st.LongestStreak)
	start, end := mustDate(st.StreakStart), mustDate(st.StreakEnd)
	s.text(margin, y, 64, "display late", 700, headline, `fill="`+s.accent+`"`)
	rangeY := y + 40
	if hasRTL(headline) { // Arabic letters drop below the line; keep them off the dates
		rangeY = y + 54
	}
	s.text(margin, rangeY, 28, "body late", 400,
		l.t("diary.range", l.date(int(start.Month()), start.Day()), l.date(int(end.Month()), end.Day())))
	if from == [2]int{} {
		return
	}
	textEnd := margin + int(ems(headline, .34)*64) + 24 // Big Shoulders bold: ~0.34em a character
	midY := y - 22
	length := (midY - from[1]) + abs(from[0]-textEnd)
	s.f(`<path class="line" style="--len:%d;--d:2.2s" d="M%d %dV%dH%d" fill="none" stroke="%s" stroke-width="3"/>`,
		length+1, from[0], from[1], midY, textEnd, s.accent)
	s.f(`<circle class="late" style="--d:2.2s" cx="%d" cy="%d" r="6" fill="%s"/>`, from[0], from[1], s.accent)
}

func inStreak(st *scan.Stats, day string) bool {
	return st.LongestStreak > 1 && day >= st.StreakStart && day <= st.StreakEnd
}

func mustDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}
