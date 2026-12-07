package scan

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// fakeHome builds a home folder with a prompt log, zsh history and one git repo.
func fakeHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(h, ".claude"), 0o755))
	// 3 prompts in 2026 (two on Apr 7, one on Apr 8), one in 2025 that must be ignored.
	must(os.WriteFile(filepath.Join(h, ".claude", "history.jsonl"), []byte(
		`{"display":"secret prompt text","timestamp":1775590000000,"project":"/x"}
{"display":"x","timestamp":1775593600000}
{"display":"x","timestamp":1775680000000}
{"display":"x","timestamp":1735700000000}
not json
`), 0o644))
	// zsh: claude twice, codex once, npx opencode once, one unrelated command.
	must(os.WriteFile(filepath.Join(h, ".zsh_history"), []byte(
		`: 1775590000:0;claude
: 1775600000:0;claude --resume
: 1778000000:0;codex exec "fix it"
: 1778000100:0;npx opencode@latest
: 1778000200:0;ls -la
`), 0o644))
	// A transcript for one April session, and a stats-cache day in April.
	must(os.MkdirAll(filepath.Join(h, ".claude", "projects", "-x"), 0o755))
	must(os.WriteFile(filepath.Join(h, ".claude", "projects", "-x", "s.jsonl"), []byte(
		`{"type":"user","timestamp":"2026-04-07T09:00:00.000Z"}
{"type":"assistant","timestamp":"2026-04-07T09:05:00.000Z"}
`), 0o644))
	must(os.WriteFile(filepath.Join(h, ".claude", "stats-cache.json"), []byte(
		`{"dailyModelTokens":[{"date":"2026-04-08","tokensByModel":{"m":1}}]}`), 0o644))
	repo := filepath.Join(h, "code", "demo")
	must(os.MkdirAll(repo, 0o755))
	git := func(date string, args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date,
			"GIT_CONFIG_NOSYSTEM=1", "HOME="+h)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("2026-04-07T10:00:00Z", "init", "-q")
	git("2026-04-07T10:00:00Z", "config", "user.email", "me@example.com")
	git("2026-04-07T10:00:00Z", "config", "user.name", "me")
	git("2026-04-07T10:00:00Z", "commit", "-q", "--allow-empty", "-m", "one")
	git("2026-05-01T10:00:00Z", "commit", "-q", "--allow-empty", "-m", "two")
	git("2026-05-02T10:00:00Z", "-c", "user.email=someone@else.com", "commit", "-q", "--allow-empty", "-m", "not mine")
	return h
}

func TestRun(t *testing.T) {
	h := fakeHome(t)
	st, err := Run(Options{Home: h, Year: 2026, Loc: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if st.Prompts != 3 {
		t.Errorf("prompts = %d, want 3", st.Prompts)
	}
	if st.Commits != 2 {
		t.Errorf("commits = %d, want 2 (the other author's commit is excluded)", st.Commits)
	}
	if st.ReposStarted != 1 {
		t.Errorf("repos started = %d, want 1", st.ReposStarted)
	}
	want := map[string]int{"Claude Code": 2, "Codex": 1, "OpenCode": 1}
	for k, v := range want {
		if st.Launches[k] != v {
			t.Errorf("launches[%s] = %d, want %d", k, st.Launches[k], v)
		}
	}
	if st.Harness != "Claude Code" {
		t.Errorf("harness = %q", st.Harness)
	}
	if st.BusiestDay != "2026-04-07" || st.BusiestDayN != 2 {
		t.Errorf("busiest = %s/%d", st.BusiestDay, st.BusiestDayN)
	}
	if st.LongestStreak != 2 {
		t.Errorf("streak = %d, want 2 (Apr 7-8)", st.LongestStreak)
	}
	if st.StreakStart != "2026-04-07" || st.StreakEnd != "2026-04-08" {
		t.Errorf("streak dates = %s..%s", st.StreakStart, st.StreakEnd)
	}
	if st.Days["2026-04-07"] != 3 { // 2 prompts + 1 commit
		t.Errorf("days[Apr 7] = %d, want 3", st.Days["2026-04-07"])
	}
	// April has a transcript and a stats-cache day; May only has commits and launches.
	cal := st.Calendar()
	if cal[3].Confidence != Measured || cal[4].Confidence != Rebuilt {
		t.Errorf("confidence = Apr %s, May %s; want measured, rebuilt", cal[3].Confidence, cal[4].Confidence)
	}
}

func TestMissingSourcesAreReported(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	st, err := Run(Options{Home: h, Year: 2026, Loc: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range st.Sources {
		if s.Found {
			t.Errorf("%s found in an empty home", s.Name)
		}
	}
}

func TestClonesCountOnceAndFutureCommitsAreSkipped(t *testing.T) {
	h := fakeHome(t)
	run := func(dir string, env []string, args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir}, args...)...)
		c.Env = append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+h), env...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// A second copy of the same repo, as when a project is cloned twice.
	run(filepath.Join(h, "code"), nil, "clone", "-q", "demo", "demo-copy")
	// A commit dated two days from now: a wrong clock, not something that happened.
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	run(filepath.Join(h, "code", "demo"), []string{"GIT_AUTHOR_DATE=" + future, "GIT_COMMITTER_DATE=" + future},
		"commit", "-q", "--allow-empty", "-m", "from the future")

	for _, year := range []int{2026, time.Now().Add(48 * time.Hour).Year()} {
		st, err := Run(Options{Home: h, Year: year, Loc: time.UTC})
		if err != nil {
			t.Fatal(err)
		}
		if year == 2026 && (st.Commits != 2 || st.ReposStarted != 1) {
			t.Errorf("%d: commits %d, repos %d; want 2 and 1 with the clone counted once", year, st.Commits, st.ReposStarted)
		}
		if st.SharedCommits != 0 || st.Machines[0].Repos != 1 {
			t.Errorf("%d: shared %d, machine repos %d; one machine shares nothing and has 1 repo", year, st.SharedCommits, st.Machines[0].Repos)
		}
		futureDay := future[:10]
		for _, c := range st.Ledger.Commits {
			if c.Day == futureDay {
				t.Errorf("%d: a commit dated %s was counted", year, futureDay)
			}
		}
	}
}

func TestReposWhereAgentsRanAreFound(t *testing.T) {
	h := fakeHome(t)
	// A work laptop's layout: the repo sits outside every usual folder, and Claude Code
	// was started in a subfolder of it.
	moved := filepath.Join(h, "Clients", "acme", "demo")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(h, "code", "demo"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(moved, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	before, err := Run(Options{Home: h, Year: 2026, Loc: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if before.Commits != 0 {
		t.Fatalf("commits %d before any agent ran there; the repo should be out of reach", before.Commits)
	}
	f, err := os.OpenFile(filepath.Join(h, ".claude", "history.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(f, `{"display":"x","timestamp":1767225600000,"project":%q}`+"\n", filepath.Join(moved, "api"))
	fmt.Fprintf(f, `{"display":"x","timestamp":1767225600000,"project":%q}`+"\n", h) // home itself is never walked
	f.Close()
	st, err := Run(Options{Home: h, Year: 2026, Loc: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if st.Commits != 2 || st.ReposStarted != 1 {
		t.Errorf("commits %d, repos %d; want 2 and 1 from the repo the agent ran in", st.Commits, st.ReposStarted)
	}
}
