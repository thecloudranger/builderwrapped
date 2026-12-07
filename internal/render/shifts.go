package render

import (
	"fmt"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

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

// Weekends, by name: Monday is 0. "fri-sat" is the working week in Saudi Arabia,
// most of the Gulf, Egypt, Jordan and Israel; "sat-sun" nearly everywhere else.
var weekends = map[string][]int{"sat-sun": {5, 6}, "fri-sat": {4, 5}, "thu-fri": {3, 4}, "fri": {4}, "sun": {6}}

// Weekends lists the names --weekend accepts.
func Weekends() []string { return []string{"sat-sun", "fri-sat", "thu-fri", "fri", "sun"} }

// WeekendDays returns the weekend's days, Monday = 0; unknown or empty is Saturday and Sunday.
func WeekendDays(name string) []int {
	if d, ok := weekends[name]; ok {
		return d
	}
	return weekends["sat-sun"]
}

// fridaySaturday: time zones whose weekend is Friday and Saturday.
var fridaySaturday = map[string]bool{
	"Asia/Riyadh": true, "Asia/Kuwait": true, "Asia/Qatar": true, "Asia/Bahrain": true,
	"Asia/Muscat": true, "Asia/Baghdad": true, "Asia/Amman": true, "Asia/Aden": true,
	"Asia/Damascus": true, "Asia/Jerusalem": true, "Asia/Tel_Aviv": true, "Asia/Dhaka": true,
	"Africa/Cairo": true, "Africa/Algiers": true, "Africa/Tripoli": true, "Africa/Khartoum": true,
}

// WeekendFor guesses the weekend from an IANA time zone name such as "Asia/Riyadh".
func WeekendFor(zone string) string {
	if fridaySaturday[zone] {
		return "fri-sat"
	}
	return "sat-sun"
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
	top := s.hero(heroText{label: storyLine(s.loc, st, "shifts"), number: pct(load[best], total),
		caption: s.loc.t("shifts.caption", s.loc.list("weekdays.long", best))})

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
			x, float64(base)-h, w, h, fill, s.ink, op, s.loc.list("weekdays.long", i), commaInt(n))
		day := s.loc.list("weekdays.short", i)
		s.text(int(x+w/2), base+36, fitBold(day, int(cw)-8, 28), "display", 700, day, `text-anchor="middle"`)
	}
	s.line(margin, base, W-margin, base, 2)

	l := s.loc
	wk := 0
	for _, d := range WeekendDays(o.Weekend) {
		wk += load[d]
	}
	weekend := fact{pct(wk, total), l.t("shifts.weekend")}
	hour, night := fact{"—", l.t("shifts.hour_none")}, fact{"—", l.t("shifts.night_none")}
	if st.Prompts > 0 {
		peak := 0
		for h, n := range st.HourCounts {
			if n > st.HourCounts[peak] {
				peak = h
			}
		}
		hour = fact{fmt.Sprintf("%02d:00", peak), l.t("shifts.hour")}
		night = fact{fmt.Sprintf("%.0f%%", nightShare(st)*100), l.t("shifts.night")}
	}
	s.facts(weekend, hour, night)
	return s.close(st, o, l.t("source.shifts"))
}
