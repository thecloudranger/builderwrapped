package scan

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var reCwd = regexp.MustCompile(`"cwd":"((?:[^"\\]|\\.)*)"`)

// agentFolders lists the folders coding agents ran in, so repos outside the usual
// places (a work laptop's ~/Workspace, ~/IdeaProjects, a company folder) are found
// too. It reads folder paths only: the "project" field of Claude Code's prompt log,
// the project keys of ~/.claude.json and the "cwd" Codex writes on the first line of
// each session. No prompt text is read.
func agentFolders(o Options) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || seen[p] || !filepath.IsAbs(p) {
			return
		}
		seen[p] = true
		out = append(out, p)
	}

	if f, err := os.Open(filepath.Join(o.Home, ".claude", "history.jsonl")); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			var row struct {
				Project string `json:"project"`
			}
			if json.Unmarshal(sc.Bytes(), &row) == nil {
				add(row.Project)
			}
		}
		f.Close()
	}

	if b, err := os.ReadFile(filepath.Join(o.Home, ".claude.json")); err == nil {
		var cfg struct {
			Projects map[string]json.RawMessage `json:"projects"`
		}
		if json.Unmarshal(b, &cfg) == nil {
			for p := range cfg.Projects {
				add(p)
			}
		}
	}

	sessions, _ := filepath.Glob(filepath.Join(o.Home, ".codex", "sessions", "*", "*", "*", "*.jsonl"))
	for _, path := range sessions {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		r := bufio.NewReaderSize(f, 64<<10)
		line, _ := r.ReadSlice('\n') // session_meta, with cwd, is the first line
		f.Close()
		if m := reCwd.FindSubmatch(line); m != nil {
			var p string
			if json.Unmarshal(append(append([]byte{'"'}, m[1]...), '"'), &p) == nil {
				add(p)
			}
		}
	}
	return out
}

// repoForFolder returns the repo a folder belongs to: the folder itself or the
// nearest parent with a .git folder, stopping at home. A folder that is not inside a
// repo is searched one level down instead, for a workspace that holds several repos.
func repoForFolder(home, dir string, seen map[string]bool, out *[]string) {
	home = filepath.Clean(home)
	// Home itself and the filesystem root would mean walking the whole disk.
	if dir == home || dir == filepath.Dir(dir) || strings.HasPrefix(home, dir+string(filepath.Separator)) {
		return
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return
	}
	for d := dir; d != home && d != filepath.Dir(d); d = filepath.Dir(d) {
		if fi, err := os.Stat(filepath.Join(d, ".git")); err == nil && fi.IsDir() {
			findRepos(d, 0, seen, out)
			return
		}
	}
	findRepos(dir, 1, seen, out)
}
