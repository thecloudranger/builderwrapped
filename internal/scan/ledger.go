package scan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
)

// Ledger is what a merge needs beyond the totals: activity by day and one fact per
// commit, so the same commit seen on two machines counts once. It holds dates,
// counts and one-way hashes of commit ids: never prompt text, paths or repo names.
type Ledger struct {
	PromptDays map[string]int `json:"prompt_days"` // prompts per date
	LaunchDays []string       `json:"launch_days"` // dates a harness was started from the shell
	Commits    []CommitFact   `json:"commits"`
	Repos      []RepoFact     `json:"repos"` // repos whose first commit is in the year
	Sites      []SiteFact     `json:"sites,omitempty"`
}

// SiteFact is one repo you committed to in the year: a hash of its first commit and
// the dates of your commits there. Name is its folder name, kept in memory for the
// sheets drawn on this machine and never saved, so a merged year shows no names.
type SiteFact struct {
	Root string   `json:"root"`
	Name string   `json:"-"`
	Days []string `json:"days"`
}

// CommitFact is one of the person's commits in the year.
type CommitFact struct {
	ID        string    `json:"id"`  // hash of the commit id: matches across machines, reveals nothing
	Day       string    `json:"day"` // local date
	Materials Materials `json:"materials"`
}

// RepoFact is a repo started in the year, known by a hash of its first commit.
type RepoFact struct {
	Root    string `json:"root"`
	Started string `json:"started"`
	Alive   bool   `json:"alive"` // a commit in the 30 days before the scan
}

// Machine is one computer's share of the year.
type Machine struct {
	Label     string   `json:"label"`
	Prompts   int      `json:"prompts"`
	Commits   int      `json:"commits"`
	Repos     int      `json:"repos"`
	Harnesses []string `json:"harnesses"`
	DiskFree  uint64   `json:"disk_free_bytes"`
	DiskTotal uint64   `json:"disk_total_bytes"`
}

// hashID turns a commit id into a short one-way id.
func hashID(commit string) string {
	sum := sha256.Sum256([]byte(commit))
	return hex.EncodeToString(sum[:8])
}

// MachineLabel names this computer by kind, not by hostname: "Mac", "Linux",
// "Android (Termux)", "Windows".
func MachineLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return "Mac"
	case "windows":
		return "Windows"
	case "android":
		return "Android (Termux)"
	case "linux":
		if strings.Contains(os.Getenv("PREFIX"), "com.termux") {
			return "Android (Termux)"
		}
		return "Linux"
	}
	return runtime.GOOS
}

// derive works out every total that depends on days and commits from the ledger:
// commits by month and day, repos started, materials, active days and streaks.
// One machine and a merge of several both end here.
func (st *Stats) derive() {
	l := st.Ledger
	months := map[string]*Month{}
	for _, m := range st.Months {
		m.Commits, m.ReposStarted = 0, 0
		months[m.Month] = &m
	}
	month := func(day string) *Month {
		k := day[:7]
		if months[k] == nil {
			months[k] = &Month{Month: k, Launches: map[string]int{}}
		}
		return months[k]
	}
	days := map[string]int{}
	for d, n := range l.PromptDays {
		days[d] += n
	}
	for _, d := range l.LaunchDays {
		days[d] += 0 // an active day even without prompts
	}

	st.Commits, st.Materials, st.SharedCommits = 0, Materials{}, 0
	seen := map[string]bool{}
	for _, c := range l.Commits {
		if seen[c.ID] {
			st.SharedCommits++
			continue
		}
		seen[c.ID] = true
		st.Commits++
		days[c.Day]++
		month(c.Day).Commits++
		st.Materials.add(c.Materials)
	}

	st.ReposStarted, st.ReposAlive = 0, 0
	repos := map[string]RepoFact{}
	for _, r := range l.Repos {
		if have, ok := repos[r.Root]; ok {
			r.Alive = r.Alive || have.Alive
			r.Started = min(r.Started, have.Started)
		}
		repos[r.Root] = r
	}
	year := fmt.Sprint(st.Year)
	for _, r := range repos {
		if !strings.HasPrefix(r.Started, year) {
			continue
		}
		st.ReposStarted++
		month(r.Started).ReposStarted++
		if r.Alive {
			st.ReposAlive++
		}
	}

	st.Months = st.Months[:0]
	for _, m := range months {
		if m.Confidence != Measured {
			m.Confidence = Rebuilt
			if m.Prompts+m.Commits+m.ReposStarted+sum(m.Launches) == 0 {
				m.Confidence = Empty
			}
		}
		st.Months = append(st.Months, *m)
	}
	sort.Slice(st.Months, func(i, j int) bool { return st.Months[i].Month < st.Months[j].Month })

	st.Sites = sites(l.Sites, st.Year)
	st.Days = days
	st.ActiveDays, st.LongestStreak, st.StreakStart, st.StreakEnd = 0, 0, "", ""
	st.BusiestDay, st.BusiestDayN, st.FirstActive = "", 0, ""
	dayStats(st, days, l.PromptDays)
}

func (m *Materials) add(o Materials) {
	m.Code += o.Code
	m.Docs += o.Docs
	m.Data += o.Data
	m.Media += o.Media
}

// Merge adds other machines' years to this one. Prompts, tokens, sessions and the
// incident counts add up; commits and repos found on more than one machine count
// once; the disk shown is the fullest one.
func Merge(base *Stats, others ...*Stats) (*Stats, error) {
	st := *base
	st.Ledger = &Ledger{PromptDays: map[string]int{}}
	st.Launches = map[string]int{}
	st.Machines, st.Sources, st.Harnesses, st.Labour = nil, nil, nil, nil
	st.Prompts, st.Tokens, st.Models, st.HourCounts = 0, 0, 0, [24]int{}
	st.Exploded = Wreckage{}
	months := map[string]*Month{}
	harnesses := map[string]*HarnessUse{}
	var order []string
	labour := newLabourBook()
	labels := map[string]int{}
	ownShared := 0 // commits each machine already counted once on its own

	for _, s := range append([]*Stats{base}, others...) {
		if s.Year != base.Year {
			return nil, fmt.Errorf("can't add %d to %d: run builderwrapped --year %d on that machine", s.Year, base.Year, base.Year)
		}
		if s.Ledger == nil {
			return nil, fmt.Errorf("that file has no ledger: make it with builderwrapped 0.2 or later")
		}
		for _, m := range s.Machines {
			if labels[m.Label]++; labels[m.Label] > 1 {
				m.Label = fmt.Sprintf("%s %d", m.Label, labels[m.Label])
			}
			st.Machines = append(st.Machines, m)
			if m.DiskTotal > 0 && (st.Exploded.DiskTotal == 0 || m.DiskFree < st.Exploded.DiskFree) {
				st.Exploded.DiskFree, st.Exploded.DiskTotal, st.Exploded.DiskMachine = m.DiskFree, m.DiskTotal, m.Label
			}
		}
		prefix := ""
		if len(s.Machines) == 1 {
			prefix = s.Machines[0].Label + ": "
		}
		for _, src := range s.Sources {
			src.Name = prefix + src.Name
			st.Sources = append(st.Sources, src)
		}
		for _, m := range s.Months {
			have := months[m.Month]
			if have == nil {
				have = &Month{Month: m.Month, Launches: map[string]int{}}
				months[m.Month] = have
			}
			have.Prompts += m.Prompts
			for k, n := range m.Launches {
				have.Launches[k] += n
			}
			if m.Confidence == Measured {
				have.Confidence = Measured
			}
		}
		for k, n := range s.Launches {
			st.Launches[k] += n
		}
		for h, n := range s.HourCounts {
			st.HourCounts[h] += n
		}
		ownShared += s.SharedCommits
		st.Prompts += s.Prompts
		st.Tokens += s.Tokens
		w := s.Exploded
		st.Exploded.RiskyCommands += w.RiskyCommands
		st.Exploded.UsageLimits += w.UsageLimits
		st.Exploded.NodeModules += w.NodeModules
		st.Exploded.AbsolutelyRight += w.AbsolutelyRight
		st.Exploded.RightInWork += w.RightInWork
		st.Exploded.Vented += w.Vented
		for i, l := range s.Labour {
			if i < len(labour) {
				labour[i].Sessions += l.Sessions
				labour[i].Hours += l.Hours
			}
		}
		for _, h := range s.Harnesses {
			have := harnesses[h.Name]
			if have == nil {
				have = &HarnessUse{Name: h.Name}
				harnesses[h.Name] = have
				order = append(order, h.Name)
			}
			have.Prompts += h.Prompts
			have.Tokens += h.Tokens
			for _, m := range h.Models {
				i := slicesIndex(have.Models, m.Model)
				if i < 0 {
					have.Models = append(have.Models, m)
				} else {
					have.Models[i].Tokens += m.Tokens
				}
			}
		}
		for d, n := range s.Ledger.PromptDays {
			st.Ledger.PromptDays[d] += n
		}
		st.Ledger.LaunchDays = append(st.Ledger.LaunchDays, s.Ledger.LaunchDays...)
		st.Ledger.Commits = append(st.Ledger.Commits, s.Ledger.Commits...)
		st.Ledger.Repos = append(st.Ledger.Repos, s.Ledger.Repos...)
		st.Ledger.Sites = append(st.Ledger.Sites, s.Ledger.Sites...)
	}

	st.Months = nil
	for _, m := range months {
		st.Months = append(st.Months, *m)
	}
	for _, name := range order {
		h := *harnesses[name]
		sortModels(h.Models)
		st.Harnesses = append(st.Harnesses, h)
		st.Models += len(h.Models)
	}
	st.Labour = labour[:]
	st.Harness = top(st.Launches)
	st.derive()
	st.SharedCommits -= ownShared
	return &st, nil
}

func slicesIndex(ms []ModelUse, model string) int {
	for i, m := range ms {
		if m.Model == model {
			return i
		}
	}
	return -1
}

func sortModels(ms []ModelUse) {
	sort.Slice(ms, func(i, j int) bool {
		if ms[i].Tokens != ms[j].Tokens {
			return ms[i].Tokens > ms[j].Tokens
		}
		return ms[i].Model < ms[j].Model
	})
}
