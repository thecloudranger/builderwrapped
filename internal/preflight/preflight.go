// Package preflight checks what builderwrapped needs before it reads anything.
package preflight

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/disk"
)

// Level says how much a check matters.
type Level int

const (
	OK   Level = iota // found and usable
	Skip              // not found; that part of the year will be thinner, nothing breaks
	Fail              // builderwrapped can't continue
)

// Check is one line of the preflight list.
type Check struct {
	Name   string
	Level  Level
	Detail string
}

// Result is the whole list plus what the run needs from it.
type Result struct {
	Checks []Check
	Opener []string // command that opens the story in a browser; nil if none
	OutDir string
}

// OK reports whether nothing failed.
func (r Result) OK() bool {
	for _, c := range r.Checks {
		if c.Level == Fail {
			return false
		}
	}
	return true
}

// Run performs every check. It only stats files and runs `git --version`.
func Run(home, outDir string) Result {
	r := Result{OutDir: outDir}
	add := func(name string, lvl Level, detail string) {
		r.Checks = append(r.Checks, Check{name, lvl, detail})
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	tilde := func(p string) string {
		if strings.HasPrefix(p, home) {
			return "~" + strings.TrimPrefix(p, home)
		}
		return p
	}

	// Harness data.
	harness := []struct{ name, path, missing string }{
		{"Claude Code", filepath.Join(home, ".claude"), "not found"},
		{"Codex", filepath.Join(home, ".codex"), "not found"},
		{"OpenCode", filepath.Join(home, ".local", "share", "opencode"), "not found"},
		{"Cursor", cursorDir(home), "not found"},
		{"Antigravity", filepath.Join(home, ".gemini", "antigravity-cli"), "not found"},
	}
	found := 0
	for _, h := range harness {
		if exists(h.path) {
			found++
			add(h.name, OK, tilde(h.path))
		} else {
			add(h.name, Skip, h.missing)
		}
	}
	if found == 0 {
		add("Coding harness", Fail, "no Claude Code, Codex, OpenCode, Cursor or Antigravity data in this home folder")
	}

	// Shell history.
	switch {
	case exists(filepath.Join(home, ".zsh_history")):
		add("Shell history", OK, "zsh")
	case exists(filepath.Join(home, ".local", "share", "fish", "fish_history")):
		add("Shell history", OK, "fish")
	case runtime.GOOS == "windows":
		add("Shell history", Skip, "PowerShell and Git Bash history have no timestamps; harness starts won't be counted")
	default:
		add("Shell history", Skip, "no zsh or fish history (bash has no timestamps)")
	}

	// git.
	if out, err := exec.Command("git", "--version").Output(); err == nil {
		add("git", OK, strings.TrimPrefix(strings.TrimSpace(string(out)), "git version "))
	} else {
		add("git", Skip, "not installed; commits and repos will be missing")
	}

	// Browser opener.
	for _, c := range openers() {
		if p, err := exec.LookPath(c[0]); err == nil {
			r.Opener = append([]string{p}, c[1:]...)
			add("Browser", OK, "opens with "+c[0])
			break
		}
	}
	if r.Opener == nil {
		add("Browser", Skip, "no opener found; open the story file yourself")
	}

	// Output folder.
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		add("Output folder", Fail, err.Error())
	} else if f, err := os.CreateTemp(outDir, ".bw-*"); err != nil {
		add("Output folder", Fail, tilde(outDir)+" is not writable")
	} else {
		f.Close()
		os.Remove(f.Name())
		add("Output folder", OK, tilde(outDir))
	}

	// Free disk: reported, and later used by the "what exploded" sheet.
	if free, ok := freeBytes(outDir); ok {
		lvl := OK
		detail := humanBytes(free) + " free"
		if free < 50<<20 {
			lvl, detail = Fail, detail+"; need at least 50 MB"
		}
		add("Disk", lvl, detail)
	}
	return r
}

func openers() [][]string {
	switch runtime.GOOS {
	case "darwin":
		return [][]string{{"open"}}
	case "windows":
		return [][]string{{"rundll32", "url.dll,FileProtocolHandler"}}
	}
	return [][]string{{"termux-open"}, {"wslview"}, {"xdg-open"}}
}

func freeBytes(path string) (uint64, bool) {
	free, _, ok := disk.Usage(path)
	return free, ok
}

// humanBytes writes decimal units the way disks are sold, as the story's sheets do.
func humanBytes(n uint64) string {
	const unit = 1000
	if n < unit {
		return "<1 KB"
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	v := float64(n) / float64(div)
	suffix := []string{"KB", "MB", "GB", "TB", "PB"}[exp]
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, suffix)
	}
	return fmt.Sprintf("%.1f %s", v, suffix)
}

// cursorDir is where Cursor keeps its chat database.
func cursorDir(home string) string {
	switch runtime.GOOS {
	case "linux":
		return filepath.Join(home, ".config", "Cursor", "User", "globalStorage", "state.vscdb")
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "Cursor", "User", "globalStorage", "state.vscdb")
		}
	}
	return filepath.Join(home, "Library", "Application Support", "Cursor", "User", "globalStorage", "state.vscdb")
}
