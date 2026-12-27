package scan

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Materials is what the year's commits added, by kind: lines of code, docs and
// config or data, and media files. Lockfiles, vendored and built files are left out.
type Materials struct {
	Code  int `json:"code_lines"`
	Docs  int `json:"doc_lines"`
	Data  int `json:"data_lines"`
	Media int `json:"media_files"`
}

// fileLineCap keeps one generated file (a dataset, a bundle) from outweighing a year
// of handwritten work: no file counts for more than this many lines in one commit.
const fileLineCap = 5000

var (
	materialKind = map[string]string{}
	skipPath     = regexp.MustCompile(`(^|/)(node_modules|vendor|dist|build|\.next|target)/|(^|/)(package-lock\.json|yarn\.lock|pnpm-lock\.yaml|go\.sum|Cargo\.lock|poetry\.lock|composer\.lock|bun\.lockb?)$|\.min\.(js|css)$`)
)

func init() {
	for kind, exts := range map[string]string{
		"code":  "go ts tsx js jsx mjs cjs py rs java kt swift rb php c h cc cpp hpp cs sh bash zsh fish sql lua dart scala ex exs vue svelte html css scss sass astro zig nim r jl m mm",
		"docs":  "md mdx txt rst adoc tex org docx pdf pptx",
		"data":  "json jsonl yaml yml toml csv tsv xml ini cfg conf env plist proto graphql",
		"media": "png jpg jpeg gif webp svg ico mp4 mov webm mp3 wav m4a ogg woff woff2 ttf otf psd fig",
	} {
		for _, e := range strings.Fields(exts) {
			materialKind[e] = kind
		}
	}
}

// addFile counts one numstat row ("added\tdeleted\tpath"; binary files show "-").
func (m *Materials) addFile(added, path string) {
	if i := strings.Index(path, " => "); i >= 0 { // a rename: keep the new name
		path = strings.Trim(path[i+4:], "{}")
	}
	if skipPath.MatchString(path) {
		return
	}
	n := 0
	for _, c := range added {
		if c < '0' || c > '9' {
			n = -1
			break
		}
		n = n*10 + int(c-'0')
	}
	switch materialKind[strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")] {
	case "media":
		m.Media++
	case "code":
		m.Code += min(max(n, 0), fileLineCap)
	case "docs":
		m.Docs += min(max(n, 0), fileLineCap)
	case "data":
		m.Data += min(max(n, 0), fileLineCap)
	}
}

// Labour is how a share of the year's agent sessions went, judged by what the
// agent did in each: edited files, searched the web, ran tests, or only read and talked.
type Labour struct {
	Mode     string  `json:"mode"`
	Sessions int     `json:"sessions"`
	Hours    float64 `json:"hours"` // active time: gaps over 15 minutes are left out
}

// Modes, in the order the sheet lists them. A session with no edits, searches or
// tests is planning: reading code and talking it through.
var Modes = []string{"Building", "Research", "Testing", "Planning"}

const (
	modeBuilding = iota
	modeResearch
	modeTesting
	modePlanning
)

// session tallies one agent session as its lines go by.
type session struct {
	tools  [3]int // building, research, testing
	active time.Duration
	last   time.Time
}

const idleGap = 15 * time.Minute

func (s *session) at(t time.Time) {
	if d := t.Sub(s.last); !s.last.IsZero() && d > 0 && d < idleGap {
		s.active += d
	}
	if t.After(s.last) {
		s.last = t
	}
}

// mode is what the session did most; a tie goes to building.
func (s *session) mode() int {
	best, n := modePlanning, 0
	for m, c := range s.tools {
		if c > n {
			best, n = m, c
		}
	}
	return best
}

var (
	testCmd  = regexp.MustCompile(`\b(go test|npm (run )?test|pnpm (run )?test|yarn test|bun test|pytest|vitest|jest|cargo test|playwright|make test|rspec|phpunit|xcodebuild test)\b`)
	writeCmd = regexp.MustCompile(`\bcat\s+>|\bsed\s+-i|\btee\s|\bgit\s+commit\b|\bapply_patch\b|\*\*\* Begin Patch`)

	// Words each pattern can't match without. Checking them first skips the regexes,
	// which are slow on long commands, for the commands that can't match anyway.
	testWords  = []string{"test", "jest", "playwright", "rspec", "phpunit"}
	writeWords = []string{"cat", "sed", "tee", "commit", "apply_patch", "Begin Patch"}
)

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// toolMode says what a tool call counts toward, or -1 for neither. cmd is the shell
// command when the tool runs one.
func toolMode(name, cmd string) int {
	n := strings.ToLower(name)
	switch {
	case n == "write" || n == "edit" || n == "multiedit" || n == "notebookedit" ||
		n == "write_file" || n == "edit_file": // Antigravity
		return modeBuilding
	case n == "websearch" || n == "webfetch" || strings.Contains(n, "search") || strings.Contains(n, "fetch") || n == "read_url_content":
		return modeResearch
	case strings.Contains(n, "chrome") || strings.Contains(n, "browser") || strings.Contains(n, "playwright") || strings.Contains(n, "devtools"):
		return modeTesting
	case containsAny(cmd, testWords) && testCmd.MatchString(cmd):
		return modeTesting
	case containsAny(cmd, writeWords) && writeCmd.MatchString(cmd):
		return modeBuilding
	}
	return -1
}

// labourBook adds finished sessions up by mode.
type labourBook [4]Labour

func newLabourBook() (b labourBook) {
	for i, m := range Modes {
		b[i].Mode = m
	}
	return b
}

func (b *labourBook) add(s *session) {
	if s.last.IsZero() {
		return
	}
	m := s.mode()
	b[m].Sessions++
	b[m].Hours += s.active.Hours()
}

func (b *labourBook) merge(o labourBook) {
	for i := range b {
		b[i].Sessions += o[i].Sessions
		b[i].Hours += o[i].Hours
	}
}
