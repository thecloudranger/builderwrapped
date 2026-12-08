package scan

import (
	"sort"
	"time"
)

// ComebackGap is the shortest break that counts as leaving a repo and coming back.
const ComebackGap = 14

// Site is one repo you committed to in the year, as the sites sheet draws it.
type Site struct {
	Name      string  // folder name; empty when the year came from another machine's file
	Days      int     // days with your commits
	Months    [12]int // those days, by month
	Lull      int     // the longest break, in days, between two days with commits
	LullFrom  string  // the last day before that break
	LullTo    string  // the day you came back
	Comebacks int     // breaks of ComebackGap days or more
}

// MonthsActive is how many months had at least one day with commits.
func (s Site) MonthsActive() (n int) {
	for _, m := range s.Months {
		if m > 0 {
			n++
		}
	}
	return n
}

// sites joins each repo's days across machines (a repo is known by its first commit)
// and ranks the repos by months worked, then by days.
func sites(facts []SiteFact, year int) []Site {
	days := map[string]map[string]bool{}
	names := map[string]string{}
	var order []string
	for _, f := range facts {
		if days[f.Root] == nil {
			days[f.Root] = map[string]bool{}
			order = append(order, f.Root)
		}
		for _, d := range f.Days {
			days[f.Root][d] = true
		}
		if f.Name != "" && names[f.Root] == "" {
			names[f.Root] = f.Name
		}
	}
	var out []Site
	for _, root := range order {
		var ds []time.Time
		for d := range days[root] {
			if t, err := time.Parse("2006-01-02", d); err == nil && t.Year() == year {
				ds = append(ds, t)
			}
		}
		if len(ds) == 0 {
			continue
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i].Before(ds[j]) })
		s := Site{Name: names[root], Days: len(ds)}
		for i, t := range ds {
			s.Months[t.Month()-1]++
			if i == 0 {
				continue
			}
			gap := int(t.Sub(ds[i-1]).Hours()/24 + .5)
			if gap >= ComebackGap {
				s.Comebacks++
			}
			if gap > s.Lull {
				s.Lull, s.LullFrom, s.LullTo = gap, ds[i-1].Format("2006-01-02"), t.Format("2006-01-02")
			}
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.MonthsActive() != b.MonthsActive() {
			return a.MonthsActive() > b.MonthsActive()
		}
		return a.Days > b.Days
	})
	return out
}
