package scan

import "testing"

func machineYear(label string, prompts map[string]int, commits []CommitFact, repos []RepoFact, free uint64) *Stats {
	st := &Stats{Year: 2026, Launches: map[string]int{},
		Ledger: &Ledger{PromptDays: prompts, Commits: commits, Repos: repos},
		Harnesses: []HarnessUse{{Name: "Claude Code", Prompts: 10, Tokens: 100,
			Models: []ModelUse{{"Claude Code", "claude-opus-5-5", 100}}}},
		Labour: []Labour{{"Building", 2, 3}, {"Research", 0, 0}, {"Testing", 1, 1}, {"Planning", 0, 0}},
	}
	for _, n := range prompts {
		st.Prompts += n
	}
	st.Exploded.Vented = 2
	st.derive()
	st.Machines = []Machine{{Label: label, Prompts: st.Prompts, Commits: st.Commits, DiskFree: free, DiskTotal: 500e9}}
	return st
}

func TestMergeAddsMachinesAndCountsSharedCommitsOnce(t *testing.T) {
	shared := CommitFact{ID: "aaa", Day: "2026-03-02", Materials: Materials{Code: 10}}
	mac := machineYear("Mac", map[string]int{"2026-03-01": 5, "2026-03-02": 5},
		[]CommitFact{shared, {ID: "bbb", Day: "2026-03-02", Materials: Materials{Docs: 4}}},
		[]RepoFact{{Root: "r1", Started: "2026-03-01", Alive: false}}, 9e9)
	phone := machineYear("Mac", map[string]int{"2026-03-03": 7},
		[]CommitFact{shared, {ID: "ccc", Day: "2026-03-03"}},
		[]RepoFact{{Root: "r1", Started: "2026-03-01", Alive: true}, {Root: "r2", Started: "2026-03-03"}}, 2e9)

	st, err := Merge(mac, phone)
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name      string
		got, want int
	}{
		{"prompts", st.Prompts, 17},
		{"commits", st.Commits, 3},
		{"shared commits", st.SharedCommits, 1},
		{"repos started", st.ReposStarted, 2},
		{"repos alive", st.ReposAlive, 1},
		{"code lines", st.Materials.Code, 10},
		{"active days", st.ActiveDays, 3},
		{"streak", st.LongestStreak, 3},
		{"vented", st.Exploded.Vented, 4},
		{"building sessions", st.Labour[0].Sessions, 4},
		{"harnesses", len(st.Harnesses), 1},
		{"harness prompts", st.Harnesses[0].Prompts, 20},
		{"models", st.Models, 1},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
	if len(st.Machines) != 2 || st.Machines[1].Label != "Mac 2" {
		t.Errorf("machines = %+v; want two, the second renamed Mac 2", st.Machines)
	}
	if st.Exploded.DiskMachine != "Mac 2" || st.Exploded.DiskFree != 2e9 {
		t.Errorf("disk = %s %d; want the fullest, Mac 2's", st.Exploded.DiskMachine, st.Exploded.DiskFree)
	}
	if _, err := Merge(mac, &Stats{Year: 2025, Ledger: &Ledger{}}); err == nil {
		t.Error("merging different years should fail")
	}
}
