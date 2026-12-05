// Package scan reads local traces of AI-assisted building (agent prompt logs,
// shell history, git) and turns them into counts. It never keeps prompt or code text.
package scan

import (
	"sort"
	"time"
)

// Options says where to look and which year to count.
type Options struct {
	Home  string   // home directory to scan (tests point this at testdata)
	Year  int      // calendar year to count
	Roots []string // extra folders that hold git repos; defaults are added under Home
	Loc   *time.Location
}

// Source records whether one input was found and what span it covers.
type Source struct {
	Name  string `json:"name"`
	Found bool   `json:"found"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Items int    `json:"items"`
}

// Month is one row of the year timeline.
type Month struct {
	Month        string         `json:"month"` // 2026-04
	Prompts      int            `json:"prompts"`
	Commits      int            `json:"commits"`
	ReposStarted int            `json:"repos_started"`
	Launches     map[string]int `json:"launches"`   // harness -> times started from the shell
	Confidence   string         `json:"confidence"` // measured | rebuilt | empty
}

// Stats is everything the posters draw.
type Stats struct {
	Year        int      `json:"year"`
	GeneratedAt string   `json:"generated_at"`
	Sources     []Source `json:"sources"`
	Months      []Month  `json:"months"`

	Prompts      int            `json:"prompts"`
	Commits      int            `json:"commits"`
	ReposStarted int            `json:"repos_started"`
	ReposAlive   int            `json:"repos_alive"` // started this year, commit in the last 30 days
	Launches     map[string]int `json:"launches"`
	Harness      string         `json:"harness_of_the_year"`

	ActiveDays    int    `json:"active_days"`
	LongestStreak int    `json:"longest_streak_days"`
	StreakStart   string `json:"longest_streak_start"`
	StreakEnd     string `json:"longest_streak_end"`
	// Days maps each active date to prompts + commits. 0 means the day was
	// active (a harness was started) but nothing was counted.
	Days        map[string]int `json:"days"`
	BusiestDay  string         `json:"busiest_day"`
	BusiestDayN int            `json:"busiest_day_prompts"`
	HourCounts  [24]int        `json:"hour_counts"` // prompts by local hour
	FirstActive string         `json:"first_active"`
}

// Run scans everything Options points at.
func Run(o Options) (*Stats, error) {
	if o.Loc == nil {
		o.Loc = time.Local
	}
	st := &Stats{Year: o.Year, GeneratedAt: time.Now().Format(time.RFC3339), Launches: map[string]int{}}
	months := map[string]*Month{}
	month := func(t time.Time) *Month {
		k := t.In(o.Loc).Format("2006-01")
		m := months[k]
		if m == nil {
			m = &Month{Month: k, Launches: map[string]int{}}
			months[k] = m
		}
		return m
	}
	days := map[string]int{}       // prompts + commits per date
	promptDays := map[string]int{} // prompts per date, for the busiest day

	// Claude Code prompt log: one line per prompt the person typed.
	prompts, src := claudePrompts(o)
	st.Sources = append(st.Sources, src)
	for _, t := range prompts {
		month(t).Prompts++
		st.Prompts++
		days[t.In(o.Loc).Format("2006-01-02")]++
		promptDays[t.In(o.Loc).Format("2006-01-02")]++
		st.HourCounts[t.In(o.Loc).Hour()]++
	}

	// Shell history: how often each harness was started.
	launches, src := shellLaunches(o)
	st.Sources = append(st.Sources, src)
	for _, l := range launches {
		month(l.At).Launches[l.Tool]++
		st.Launches[l.Tool]++
		days[l.At.In(o.Loc).Format("2006-01-02")] += 0 // an active day even without prompts
	}

	// Git: commits by the person, and repos whose first commit falls in the year.
	g, src := gitActivity(o)
	st.Sources = append(st.Sources, src)
	for _, t := range g.Commits {
		month(t).Commits++
		st.Commits++
		days[t.In(o.Loc).Format("2006-01-02")]++
	}
	for _, t := range g.RepoStarts {
		month(t).ReposStarted++
		st.ReposStarted++
	}
	st.ReposAlive = g.Alive

	// Timeline in order. Token data arrives in slice 3; until then every month is rebuilt.
	for _, m := range months {
		if m.Prompts+m.Commits+m.ReposStarted+sum(m.Launches) == 0 {
			m.Confidence = "empty"
		} else {
			m.Confidence = "rebuilt"
		}
		st.Months = append(st.Months, *m)
	}
	sort.Slice(st.Months, func(i, j int) bool { return st.Months[i].Month < st.Months[j].Month })

	st.Harness = top(st.Launches)
	dayStats(st, days, promptDays)
	st.Days = days
	return st, nil
}

func sum(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return
}

func top(m map[string]int) string {
	best, bn := "", 0
	for k, v := range m {
		if v > bn || (v == bn && k < best) {
			best, bn = k, v
		}
	}
	return best
}

func dayStats(st *Stats, days, promptDays map[string]int) {
	keys := make([]string, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	st.ActiveDays = len(keys)
	if len(keys) == 0 {
		return
	}
	st.FirstActive = keys[0]
	run, prev, start := 0, time.Time{}, ""
	for _, k := range keys {
		d, _ := time.Parse("2006-01-02", k)
		if !prev.IsZero() && d.Sub(prev) == 24*time.Hour {
			run++
		} else {
			run, start = 1, k
		}
		if run > st.LongestStreak {
			st.LongestStreak, st.StreakStart, st.StreakEnd = run, start, k
		}
		prev = d
		if promptDays[k] > st.BusiestDayN {
			st.BusiestDay, st.BusiestDayN = k, promptDays[k]
		}
	}
}

func inYear(t time.Time, o Options) bool { return t.In(o.Loc).Year() == o.Year }

func span(src *Source, ts []time.Time, loc *time.Location) {
	for _, t := range ts {
		d := t.In(loc).Format("2006-01-02")
		if src.From == "" || d < src.From {
			src.From = d
		}
		if d > src.To {
			src.To = d
		}
	}
}
