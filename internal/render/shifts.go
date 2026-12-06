package render

import (
	"fmt"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

var weekdayNames = [7]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

// weekdayLoad adds each day's prompts and commits to its weekday, Monday first.
func weekdayLoad(st *scan.Stats) (load [7]int, total int) {
	for d, n := range st.Days {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			continue
		}
		i := (int(t.Weekday()) + 6) % 7
		load[i] += n
		total += n
	}
	return load, total
}

// shiftsReady: the week only says something once there are a few weeks of work in it.
func shiftsReady(st *scan.Stats) bool {
	_, total := weekdayLoad(st)
	return len(st.Days) >= 14 && total > 0
}

// busiestWeekday is the weekday with the most prompts and commits.
func busiestWeekday(load [7]int) int {
	best := 0
	for i, n := range load {
		if n > load[best] {
			best = i
		}
	}
	return best
}

func pct(part, whole int) string {
	if whole == 0 {
		return "0%"
	}
	return fmt.Sprintf("%.0f%%", float64(part)*100/float64(whole))
}

// Shifts draws the shift log: the year's prompts and commits by weekday, the
// busiest day lit, and when in the day and week the work happened.
func Shifts(st *scan.Stats, o Opts) string {
	s := newSheet("shifts", o)
	load, total := weekdayLoad(st)
	best := busiestWeekday(load)
	top := s.hero(heroText{label: storyLine(st, "shifts"), number: pct(load[best], total),
		caption: fmt.Sprintf("of your prompts and commits landed on a %s", weekdayNames[best])})

	// One bar a weekday against the busiest; only the busiest is filled.
	const base = 905
	chartTop := top + 10
	cw := float64(W-2*margin) / 7
	for i, n := range load {
		h := float64(base-chartTop) * float64(n) / float64(max(load[best], 1))
		x := float64(margin) + float64(i)*cw + cw*.16
		w := cw * .68
		fill, op := "none", `stroke-opacity=".6"`
		if i == best {
			fill, op = s.accent, ""
		}
		s.f(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="%s" stroke-width="2" %s><title>%s: %s</title></rect>`,
			x, float64(base)-h, w, h, fill, s.ink, op, weekdayNames[i], commaInt(n))
		s.text(int(x+w/2), base+36, 28, "display", 700, weekdayNames[i][:3], `text-anchor="middle"`)
	}
	s.line(margin, base, W-margin, base, 2)

	weekend := fact{pct(load[5]+load[6], total), "of it on weekends"}
	hour, night := fact{"—", "busiest hour: no prompts"}, fact{"—", "after 10pm: no prompts"}
	if st.Prompts > 0 {
		peak := 0
		for h, n := range st.HourCounts {
			if n > st.HourCounts[peak] {
				peak = h
			}
		}
		hour = fact{fmt.Sprintf("%02d:00", peak), "busiest hour for prompts"}
		night = fact{fmt.Sprintf("%.0f%%", nightShare(st)*100), "of prompts after 10pm"}
	}
	s.facts(weekend, hour, night)
	return s.close(st, o, "prompt and commit dates and prompt hours")
}
