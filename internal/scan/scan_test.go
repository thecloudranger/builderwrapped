package scan

import (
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
	conf := map[string]string{}
	for _, m := range st.Months {
		conf[m.Month] = m.Confidence
	}
	// April has a transcript and a stats-cache day; May only has commits and launches.
	if conf["2026-04"] != "measured" || conf["2026-05"] != "rebuilt" {
		t.Errorf("confidence = %v, want Apr measured, May rebuilt", conf)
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
