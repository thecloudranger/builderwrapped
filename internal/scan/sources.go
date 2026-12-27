package scan

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/diag"
)

// claudePrompts reads ~/.claude/history.jsonl. Claude Code keeps this prompt log
// even after it deletes old transcripts, so it reaches further back than projects/.
// Only timestamps are kept. The one thing read from a prompt is whether it is the
// /rate-limit-options command, which Claude Code offers when a usage limit is hit,
// and whether it vents; the text itself is dropped.
func claudePrompts(o Options) (prompts, limits []time.Time, vented int, src Source) {
	src = Source{Name: "Claude Code prompt log"}
	path := filepath.Join(o.Home, ".claude", "history.jsonl")
	diag.Printf("claude prompt log: %s", diag.File(path))
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, src
	}
	defer f.Close()
	src.Found = true
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	lines, bad, other := 0, 0, 0
	defer func() {
		diag.Printf("claude prompt log: %d lines, %d unreadable, %d outside %d", lines, bad, other, o.Year)
	}()
	for sc.Scan() {
		lines++
		var row struct {
			Timestamp json.Number `json:"timestamp"`
			Display   string      `json:"display"`
		}
		if json.Unmarshal(sc.Bytes(), &row) != nil {
			bad++
			continue
		}
		t, ok := parseTS(string(row.Timestamp))
		if !ok {
			bad++
			continue
		}
		if !inYear(t, o) {
			other++
			continue
		}
		prompts = append(prompts, t)
		if strings.HasPrefix(row.Display, "/rate-limit-options") {
			limits = append(limits, t)
		}
		if venting.MatchString(row.Display) {
			vented++
		}
	}
	if err := sc.Err(); err != nil {
		diag.Printf("claude prompt log: stopped reading: %v", err)
	}
	src.Items = len(prompts)
	span(&src, prompts, o.Loc)
	return prompts, limits, vented, src
}

// parseTS accepts epoch seconds, epoch milliseconds or RFC 3339.
func parseTS(s string) (time.Time, bool) {
	s = strings.Trim(s, `"`)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 1e11 {
			return time.UnixMilli(n), true
		}
		return time.Unix(n, 0), true
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

// Launch is one time a harness was started from the shell.
type Launch struct {
	Tool string
	At   time.Time
}

// Harnesses counted from shell history, by the command word that starts them.
var harnessCmd = map[string]string{
	"claude": "Claude Code", "codex": "Codex", "opencode": "OpenCode", "gemini": "Gemini CLI",
	"aider": "Aider", "cursor-agent": "Cursor", "amp": "Amp", "goose": "Goose", "crush": "Crush",
	"qwen": "Qwen Code", "pi": "Pi", "droid": "Droid", "kiro-cli": "Kiro", "copilot": "Copilot CLI",
	"agy": "Antigravity",
}

var zshLine = regexp.MustCompile(`^: (\d+):\d+;(.*)$`)

// shellResult is what shell history says about the year.
type shellResult struct {
	Launches []Launch
	Risky    int // commands matching riskyCmd
}

// shellHistory reads zsh extended history and fish history. Bash history has no
// timestamps by default, so it is skipped.
func shellHistory(o Options) (shellResult, Source) {
	src := Source{Name: "Shell history"}
	var res shellResult
	add := func(ts int64, cmd string) {
		if !inYear(time.Unix(ts, 0), o) {
			return
		}
		if risky([]byte(cmd)) {
			res.Risky++
		}
		fields := strings.Fields(cmd)
		if len(fields) == 0 {
			return
		}
		w := filepath.Base(fields[0])
		if w == "npx" || w == "bunx" {
			if len(fields) < 2 {
				return
			}
			w = strings.Split(strings.TrimPrefix(fields[1], "@anthropic-ai/"), "@")[0]
			if w == "claude-code" {
				w = "claude"
			}
		}
		tool, ok := harnessCmd[w]
		if !ok {
			return
		}
		res.Launches = append(res.Launches, Launch{tool, time.Unix(ts, 0)})
	}
	for _, p := range shellFiles(o.Home) {
		diag.Printf("shell history: %s", diag.File(p))
	}
	if f, err := os.Open(filepath.Join(o.Home, ".zsh_history")); err == nil {
		src.Found = true
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			if m := zshLine.FindStringSubmatch(sc.Text()); m != nil {
				ts, _ := strconv.ParseInt(m[1], 10, 64)
				add(ts, m[2])
			}
		}
		f.Close()
	}
	if f, err := os.Open(filepath.Join(o.Home, ".local", "share", "fish", "fish_history")); err == nil {
		src.Found = true
		sc := bufio.NewScanner(f)
		var cmd string
		for sc.Scan() {
			l := sc.Text()
			if strings.HasPrefix(l, "- cmd: ") {
				cmd = strings.TrimPrefix(l, "- cmd: ")
			} else if strings.HasPrefix(l, "  when: ") && cmd != "" {
				ts, _ := strconv.ParseInt(strings.TrimPrefix(l, "  when: "), 10, 64)
				add(ts, cmd)
				cmd = ""
			}
		}
		f.Close()
	}
	diag.Printf("shell history: %d harness starts, %d risky commands in %d", len(res.Launches), res.Risky, o.Year)
	src.Items = len(res.Launches)
	ts := make([]time.Time, len(res.Launches))
	for i, l := range res.Launches {
		ts[i] = l.At
	}
	span(&src, ts, o.Loc)
	return res, src
}

// GitResult holds what git says about the year.
type GitResult struct {
	Commits    []CommitFact // the person's commits in the year, with what each added
	Repos      []RepoFact   // repos whose first commit is in the year
	Sites      []SiteFact   // each repo with your commits in the year, and the days they fell on
	NodeModule int          // repos with a node_modules folder still on disk
}

// Folders under Home where people keep repos.
var defaultRoots = []string{"code", "dev", "projects", "src", "repos", "workspace", "work", "git", "github", "Developer", "Documents/GitHub", "Documents/code", "Documents/research"}

// gitActivity finds repos up to three levels below each root and counts commits
// whose author email is one the person uses (global config plus each repo's own).
func gitActivity(o Options) (GitResult, Source) {
	src := Source{Name: "Git repos"}
	var res GitResult
	roots := append([]string{}, o.Roots...)
	for _, r := range defaultRoots {
		roots = append(roots, filepath.Join(o.Home, r))
	}
	seen := map[string]bool{}
	var repos []string
	present := 0
	for _, r := range roots {
		if fi, err := os.Stat(r); err == nil && fi.IsDir() {
			present++
		}
		findRepos(r, 3, seen, &repos)
	}
	fromRoots := len(repos)
	folders := agentFolders(o)
	for _, d := range folders {
		repoForFolder(o.Home, d, seen, &repos)
	}
	diag.Printf("git: %d agent folders added %d repos outside the usual folders", len(folders), len(repos)-fromRoots)
	global := strings.ToLower(strings.TrimSpace(gitOut(o.Home, "config", "--global", "user.email")))
	diag.Printf("git: %d of %d repo folders exist, %d repos found, global user.email set: %v", present, len(roots), len(repos), global != "")
	logStart := time.Now()
	type slow struct {
		repo string
		took time.Duration
	}
	var slowest []slow
	now := time.Now()
	cutoff := now.AddDate(0, 0, -30)
	var measure []repoEmails
	// Clones and copies of one repo share commits and a root commit: each commit and each
	// repo counts once, so one machine never reports "shared" commits with itself.
	seenCommit, seenRoot := map[string]bool{}, map[string]bool{}
	future, clones := 0, 0
	for _, repo := range repos {
		if fi, err := os.Stat(filepath.Join(repo, "node_modules")); err == nil && fi.IsDir() {
			res.NodeModule++
		}
		emails := map[string]bool{}
		if global != "" {
			emails[global] = true
		}
		if e := strings.ToLower(strings.TrimSpace(gitOut(repo, "config", "user.email"))); e != "" {
			emails[e] = true
		}
		// %H commit, %at author time, %ae author email; all branches.
		t0 := time.Now()
		out := gitOut(repo, "log", "--all", "--format=%H %at %ae")
		slowest = append(slowest, slow{repo, time.Since(t0)})
		var first, last time.Time
		root := ""
		mine, ahead := 0, 0
		var yours []CommitFact
		for _, line := range strings.Split(out, "\n") {
			parts := strings.Fields(line)
			if len(parts) != 3 {
				continue
			}
			hash := parts[0]
			parts = parts[1:]
			ts, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil {
				continue
			}
			t := time.Unix(ts, 0)
			if first.IsZero() || t.Before(first) {
				first, root = t, hash
			}
			if t.After(last) {
				last = t
			}
			if len(emails) > 0 && !emails[strings.ToLower(parts[1])] {
				continue
			}
			mine++
			if t.After(now) { // a wrong clock or a rewritten date; it can't have happened yet
				ahead++
				continue
			}
			if inYear(t, o) && !seenCommit[hash] {
				seenCommit[hash] = true
				yours = append(yours, CommitFact{ID: hash, Day: t.In(o.Loc).Format("2006-01-02")})
			}
		}
		if mine == 0 {
			continue
		}
		if seenRoot[root] {
			clones++
			continue
		}
		seenRoot[root] = true
		future += ahead
		if len(yours) > 0 {
			measure = append(measure, repoEmails{repo, emails})
			res.Commits = append(res.Commits, yours...)
			res.Sites = append(res.Sites, siteFact(root, repo, yours))
		}
		src.Items++
		if !first.IsZero() && inYear(first, o) {
			res.Repos = append(res.Repos, RepoFact{Root: hashID(root), Started: first.In(o.Loc).Format("2006-01-02"), Alive: last.After(cutoff)})
		}
	}
	if future+clones > 0 {
		diag.Printf("git: skipped %d commits dated in the future and %d clones of repos already read", future, clones)
	}
	sort.Slice(slowest, func(i, j int) bool { return slowest[i].took > slowest[j].took })
	for _, s := range slowest[:min(3, len(slowest))] {
		diag.Printf("git: slow log %s %s", diag.Repo(s.repo), s.took.Round(time.Millisecond))
	}
	diag.Printf("git: read %d repos in %s; %d have your commits, %d with commits in %d", len(repos), time.Since(logStart).Round(time.Millisecond), src.Items, len(measure), o.Year)
	matStart := time.Now()
	added := gitMaterials(measure, o)
	diag.Printf("git: diff stats for %d repos in %s", len(measure), time.Since(matStart).Round(time.Millisecond))
	for i := range res.Commits {
		c := &res.Commits[i]
		c.Materials = added[c.ID]
		c.ID = hashID(c.ID) // the raw id never leaves this function
	}
	src.Found = src.Items > 0
	for _, c := range res.Commits {
		if src.From == "" || c.Day < src.From {
			src.From = c.Day
		}
		src.To = max(src.To, c.Day)
	}
	return res, src
}

type repoEmails struct {
	repo   string
	emails map[string]bool
}

// gitMaterials finds what each of the year's own commits added, by kind. Diffs are the
// costly part, so git is asked only for this year's commits by the person's emails,
// a few repos at a time.
func gitMaterials(repos []repoEmails, o Options) map[string]Materials {
	results := make([]map[string]Materials, len(repos))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			args := []string{"log", "--all", "--no-merges", "--numstat", "--format=@%H %ae",
				fmt.Sprintf("--since=%d-01-01", o.Year), fmt.Sprintf("--until=%d-01-01", o.Year+1)}
			for e := range r.emails {
				args = append(args, "--author="+e)
			}
			results[i] = map[string]Materials{}
			mine, hash := false, ""
			for _, line := range strings.Split(gitOut(r.repo, args...), "\n") {
				line = strings.TrimRight(line, "\r") // Windows git can end lines with CRLF
				if head, ok := strings.CutPrefix(line, "@"); ok {
					hash, head, _ = strings.Cut(head, " ")
					mine = len(r.emails) == 0 || r.emails[strings.ToLower(head)]
					continue
				}
				if row := strings.SplitN(line, "\t", 3); mine && len(row) == 3 {
					m := results[i][hash]
					m.addFile(row[0], row[2])
					results[i][hash] = m
				}
			}
		}()
	}
	wg.Wait()
	all := map[string]Materials{}
	for _, r := range results {
		for h, m := range r {
			all[h] = m
		}
	}
	return all
}

func findRepos(dir string, depth int, seen map[string]bool, out *[]string) {
	if depth < 0 {
		return
	}
	if fi, err := os.Stat(filepath.Join(dir, ".git")); err == nil && fi.IsDir() {
		real, _ := filepath.EvalSymlinks(dir)
		if !seen[real] {
			seen[real] = true
			*out = append(*out, dir)
		}
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() || strings.HasPrefix(n, ".") || n == "node_modules" || n == "vendor" {
			continue
		}
		findRepos(filepath.Join(dir, n), depth-1, seen, out)
	}
}

// gitOut runs git in dir and returns its output. A failing `git log` is logged; `git
// config` exits 1 when a key is unset, which is normal.
func gitOut(dir string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	b, err := cmd.Output()
	if err != nil && len(args) > 0 && args[0] != "config" {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			msg += ": " + strings.SplitN(strings.TrimSpace(string(ee.Stderr)), "\n", 2)[0]
		}
		diag.Printf("git %s failed in %s: %s", args[0], diag.Repo(dir), msg)
	}
	return string(b)
}

// shellFiles lists the history files builderwrapped knows about, including ones it
// can't use (no timestamps), so a debug log shows what this machine has.
func shellFiles(home string) []string {
	files := []string{
		filepath.Join(home, ".zsh_history"),
		filepath.Join(home, ".local", "share", "fish", "fish_history"),
		filepath.Join(home, ".bash_history"),
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		files = append(files, filepath.Join(appData, "Microsoft", "Windows", "PowerShell", "PSReadLine", "ConsoleHost_history.txt"))
	}
	return files
}

// siteFact is one repo's working days in the year, from your commits in it. Its folder
// name is kept for the sites sheet on this machine only: it is never written out.
func siteFact(root, repo string, yours []CommitFact) SiteFact {
	seen := map[string]bool{}
	var days []string
	for _, c := range yours {
		if !seen[c.Day] {
			seen[c.Day] = true
			days = append(days, c.Day)
		}
	}
	sort.Strings(days)
	return SiteFact{Root: hashID(root), Name: filepath.Base(repo), Days: days}
}
