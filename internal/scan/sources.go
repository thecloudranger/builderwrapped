package scan

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// claudePrompts reads ~/.claude/history.jsonl. Claude Code keeps this prompt log
// even after it deletes old transcripts, so it reaches further back than projects/.
// Only timestamps are kept. The one thing read from a prompt is whether it is the
// /rate-limit-options command, which Claude Code offers when a usage limit is hit,
// and whether it vents; the text itself is dropped.
func claudePrompts(o Options) (prompts, limits []time.Time, vented int, src Source) {
	src = Source{Name: "Claude Code prompt log"}
	f, err := os.Open(filepath.Join(o.Home, ".claude", "history.jsonl"))
	if err != nil {
		return nil, nil, 0, src
	}
	defer f.Close()
	src.Found = true
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var row struct {
			Timestamp json.Number `json:"timestamp"`
			Display   string      `json:"display"`
		}
		if json.Unmarshal(sc.Bytes(), &row) != nil {
			continue
		}
		t, ok := parseTS(string(row.Timestamp))
		if !ok || !inYear(t, o) {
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
		if riskyCmd.MatchString(cmd) {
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
	Commits    []time.Time
	RepoStarts []time.Time
	Alive      int
	NodeModule int       // repos with a node_modules folder still on disk
	Materials  Materials // what the year's own commits added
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
	for _, r := range roots {
		findRepos(r, 3, seen, &repos)
	}
	global := strings.ToLower(strings.TrimSpace(gitOut(o.Home, "config", "--global", "user.email")))
	cutoff := time.Now().AddDate(0, 0, -30)
	var measure []repoEmails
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
		// %at author time, %ae author email; all branches.
		out := gitOut(repo, "log", "--all", "--format=%at %ae")
		var first time.Time
		var last time.Time
		mine, mineThisYear := 0, 0
		for _, line := range strings.Split(out, "\n") {
			parts := strings.Fields(line)
			if len(parts) != 2 {
				continue
			}
			ts, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil {
				continue
			}
			t := time.Unix(ts, 0)
			if first.IsZero() || t.Before(first) {
				first = t
			}
			if t.After(last) {
				last = t
			}
			if len(emails) > 0 && !emails[strings.ToLower(parts[1])] {
				continue
			}
			mine++
			if inYear(t, o) {
				res.Commits = append(res.Commits, t)
				mineThisYear++
			}
		}
		if mine == 0 {
			continue
		}
		if mineThisYear > 0 {
			measure = append(measure, repoEmails{repo, emails})
		}
		src.Items++
		if !first.IsZero() && inYear(first, o) {
			res.RepoStarts = append(res.RepoStarts, first)
			if last.After(cutoff) {
				res.Alive++
			}
		}
	}
	res.Materials = gitMaterials(measure, o)
	src.Found = src.Items > 0
	span(&src, res.Commits, o.Loc)
	return res, src
}

type repoEmails struct {
	repo   string
	emails map[string]bool
}

// gitMaterials adds up what the year's own commits added, by kind. Diffs are the
// costly part, so git is asked only for this year's commits by the person's emails,
// a few repos at a time.
func gitMaterials(repos []repoEmails, o Options) (total Materials) {
	results := make([]Materials, len(repos))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			args := []string{"log", "--all", "--no-merges", "--numstat", "--format=@%ae",
				fmt.Sprintf("--since=%d-01-01", o.Year), fmt.Sprintf("--until=%d-01-01", o.Year+1)}
			for e := range r.emails {
				args = append(args, "--author="+e)
			}
			mine := false
			for _, line := range strings.Split(gitOut(r.repo, args...), "\n") {
				if email, ok := strings.CutPrefix(line, "@"); ok {
					mine = len(r.emails) == 0 || r.emails[strings.ToLower(email)]
					continue
				}
				if row := strings.SplitN(line, "\t", 3); mine && len(row) == 3 {
					results[i].addFile(row[0], row[2])
				}
			}
		}()
	}
	wg.Wait()
	for _, m := range results {
		total.Code += m.Code
		total.Docs += m.Docs
		total.Data += m.Data
		total.Media += m.Media
	}
	return total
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

func gitOut(dir string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	b, _ := cmd.Output()
	return string(b)
}
