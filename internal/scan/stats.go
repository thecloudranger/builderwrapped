// Package scan reads local traces of AI-assisted building (agent prompt logs,
// shell history, git) and turns them into counts. It never keeps prompt or code text.
package scan

import (
	"sort"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/diag"
)

// Options says where to look and which year to count.
type Options struct {
	Machine string   // label for this computer; MachineLabel() when empty
	Home    string   // home directory to scan (tests point this at testdata)
	Year    int      // calendar year to count
	Roots   []string // extra folders that hold git repos; defaults are added under Home
	Loc     *time.Location
	NoGit   bool // the browser build: there is no git to run, so repos aren't looked for

	// Progress hooks for the terminal UI; both may be nil.
	OnStart func(source string)
	OnDone  func(Source)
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
	Launches     map[string]int `json:"launches"` // harness -> times started from the shell
	Confidence   Confidence     `json:"confidence"`
}

// Confidence says how a month's numbers were obtained.
type Confidence string

const (
	Measured Confidence = "measured" // agent token logs cover the month
	Rebuilt  Confidence = "rebuilt"  // logs are gone; counted from prompt log, git and shell
	Empty    Confidence = "empty"    // no activity found
)

// Calendar returns the twelve months of st.Year in order; months with no row are zero.
func (st *Stats) Calendar() [12]Month {
	var cal [12]Month
	for _, m := range st.Months {
		if t, err := time.Parse("2006-01", m.Month); err == nil && t.Year() == st.Year {
			cal[t.Month()-1] = m
		}
	}
	return cal
}

// Stats is everything the posters draw.
type Stats struct {
	Year        int      `json:"year"`
	GeneratedAt string   `json:"generated_at"`
	ReadSeconds float64  `json:"read_seconds"` // how long the scan took; no model is ever called
	Sources     []Source `json:"sources"`
	NoGit       bool     `json:"no_git,omitempty"` // read without git (the browser build): commits and repos are unknown, not zero
	Months      []Month  `json:"months"`

	Prompts      int            `json:"prompts"`
	Commits      int            `json:"commits"`
	ReposStarted int            `json:"repos_started"`
	ReposAlive   int            `json:"repos_alive"` // started this year, commit in the last 30 days
	Sites        []Site         `json:"-"`           // repos you committed to, busiest first; see sites.go
	Launches     map[string]int `json:"launches"`
	Harness      string         `json:"harness_of_the_year"`

	Exploded  Wreckage  `json:"exploded"`
	Materials Materials `json:"materials"` // what the year's commits added
	Labour    []Labour  `json:"labour"`    // agent sessions by what they mostly did, in Modes order

	Machines      []Machine `json:"machines"`       // one per computer the year was read from
	SharedCommits int       `json:"shared_commits"` // commits seen on more than one machine, counted once
	Ledger        *Ledger   `json:"ledger"`         // what a merge needs; see Ledger

	Harnesses []HarnessUse `json:"harnesses"` // in reading order
	Tokens    int64        `json:"tokens"`    // fresh input + output, all harnesses
	Models    int          `json:"models"`    // distinct harness/model pairs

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
	if o.Machine == "" {
		o.Machine = MachineLabel()
	}
	started := time.Now()
	diag.Printf("scan: year %d, machine %s, home %s, %d extra roots", o.Year, o.Machine, o.Home, len(o.Roots))
	st := &Stats{Year: o.Year, NoGit: o.NoGit, GeneratedAt: started.Format(time.RFC3339), Launches: map[string]int{},
		Ledger: &Ledger{PromptDays: map[string]int{}}}
	defer func() { st.ReadSeconds = time.Since(started).Seconds() }()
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
	day := func(t time.Time) string { return t.In(o.Loc).Format("2006-01-02") }

	// Git is mostly waiting on git itself, so it runs while the harness logs are read.
	type gitDone struct {
		res GitResult
		src Source
	}
	gitCh := make(chan gitDone, 1)
	go func() {
		if o.NoGit {
			gitCh <- gitDone{src: Source{Name: "Git repos"}}
			return
		}
		g, src := gitActivity(o)
		gitCh <- gitDone{g, src}
	}()

	// Coding harnesses: every prompt typed, and tokens per model.
	labour := newLabourBook()
	for _, r := range harnessReaders {
		o.start(r.name)
		u, src := r.read(o)
		st.add(o, src)
		for _, t := range u.prompts {
			month(t).Prompts++
			st.Ledger.PromptDays[day(t)]++
			st.HourCounts[t.In(o.Loc).Hour()]++
		}
		st.Exploded.add(u.wreck)
		labour.merge(u.labour)
		st.Exploded.UsageLimits += distinctHours(u.limits)
		if h := u.harness(r.name); src.Found || h.Tokens > 0 {
			st.Harnesses = append(st.Harnesses, h)
			st.Prompts += h.Prompts
			st.Tokens += h.Tokens
			st.Models += len(h.Models)
		}
	}
	st.Labour = labour[:]

	// Shell history: how often each harness was started.
	o.start("Shell history")
	shell, src := shellHistory(o)
	st.add(o, src)
	st.Exploded.RiskyCommands += shell.Risky // added to the agents' own, counted with the transcripts
	for _, l := range shell.Launches {
		month(l.At).Launches[l.Tool]++
		st.Launches[l.Tool]++
		st.Ledger.LaunchDays = append(st.Ledger.LaunchDays, day(l.At))
	}

	// Git: the person's commits, and repos whose first commit falls in the year.
	o.start("Git repos")
	g := <-gitCh
	st.add(o, g.src)
	st.Ledger.Commits, st.Ledger.Repos, st.Ledger.Sites = g.res.Commits, g.res.Repos, g.res.Sites
	st.Exploded.NodeModules = g.res.NodeModule
	st.Exploded.DiskFree, st.Exploded.DiskTotal = disk(o.Home)

	// Months with token logs on disk are measured; derive marks the rest.
	o.start("Agent token logs")
	measured, src := measuredMonths(o)
	st.add(o, src)
	for k := range measured {
		month(time.Date(o.Year, mustMonth(k), 1, 12, 0, 0, 0, o.Loc)).Confidence = Measured
	}
	for _, m := range months {
		st.Months = append(st.Months, *m)
	}

	st.Harness = top(st.Launches)
	st.derive()
	st.Exploded.DiskMachine = o.Machine
	st.Machines = []Machine{{Label: o.Machine, Prompts: st.Prompts, Commits: st.Commits, Repos: g.src.Items,
		Harnesses: harnessNames(st.Harnesses), DiskFree: st.Exploded.DiskFree, DiskTotal: st.Exploded.DiskTotal}}
	return st, nil
}

func harnessNames(hs []HarnessUse) (out []string) {
	for _, h := range hs {
		out = append(out, h.Name)
	}
	return out
}

// distinctHours counts the different hours in ts: a limit shows up as a notice, an
// error and a command within minutes, and should count once.
func distinctHours(ts []time.Time) int {
	seen := map[int64]bool{}
	for _, t := range ts {
		seen[t.Unix()/3600] = true
	}
	return len(seen)
}

// SourceNames lists the sources in the order Run reads them.
var SourceNames = []string{"Claude Code", "Codex", "OpenCode", "Shell history", "Git repos", "Agent token logs"}

// stepName is the step Run is on, for timing it in the debug log. Run reads its sources
// one after another, so one name at a time is enough.
var stepName string

func (o Options) start(name string) {
	stepName = name
	diag.Begin(name)
	if o.OnStart != nil {
		o.OnStart(name)
	}
}

func (st *Stats) add(o Options, src Source) {
	diag.Printf("source %-24s found=%-5v items=%-6d %s..%s  %s", src.Name, src.Found, src.Items, src.From, src.To, diag.End(stepName))
	st.Sources = append(st.Sources, src)
	if o.OnDone != nil {
		o.OnDone(src)
	}
}

func mustMonth(k string) time.Month {
	t, _ := time.Parse("2006-01", k)
	return t.Month()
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
