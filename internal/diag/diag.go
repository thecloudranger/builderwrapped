// Package diag keeps a run log that testers can share: what was found, how long each
// step took, and what failed. Every line is cleaned before it is stored: the home folder
// becomes ~, the user name becomes <user>, repo folder names are replaced by a short
// hash, and no prompt, command or code text is ever passed in.
package diag

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	mu      sync.Mutex
	lines   []string
	started = time.Now()
	home    string
	homeRe  *regexp.Regexp // home with either slash, and any case on Windows
	uname   string
	marks   = map[string]time.Time{}
)

// Start records who and where the run is, after setting the home folder to hide.
func Start(version, homeDir string, args []string) {
	mu.Lock()
	home = filepath.Clean(homeDir)
	homeRe = homePattern(home)
	if u, err := user.Current(); err == nil {
		uname = u.Username
		if i := strings.LastIndexAny(uname, `\/`); i >= 0 { // DOMAIN\name on Windows
			uname = uname[i+1:]
		}
	}
	mu.Unlock()
	Printf("builderwrapped %s, %s/%s, %s, %d CPUs", version, runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.NumCPU())
	Printf("os: %s", osVersion())
	Printf("terminal: %s", terminal())
	zone, off := time.Now().Zone()
	Printf("time zone: %s (UTC%+d)", zone, off/3600)
	Printf("args: %s", strings.Join(redactArgs(args), " "))
}

// homePattern matches the home folder however it is written: with / or \ (or both,
// as Git Bash passes them on Windows), and in any case on Windows.
func homePattern(home string) *regexp.Regexp {
	parts := strings.FieldsFunc(home, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return nil
	}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = regexp.QuoteMeta(p)
	}
	pat := strings.Join(quoted, `[\\/]+`)
	if strings.HasPrefix(home, "/") || strings.HasPrefix(home, `\`) {
		pat = `[\\/]+` + pat
	}
	if runtime.GOOS == "windows" {
		pat = "(?i)" + pat
	}
	return regexp.MustCompile(pat + `\b`)
}

// Printf adds one line, timed from the start of the run.
func Printf(format string, a ...any) {
	msg := Clean(fmt.Sprintf(format, a...))
	mu.Lock()
	defer mu.Unlock()
	for _, l := range strings.Split(strings.TrimRight(msg, "\n"), "\n") {
		lines = append(lines, fmt.Sprintf("%8.3fs  %s", time.Since(started).Seconds(), l))
	}
}

// Begin and End time a named step.
func Begin(name string) {
	mu.Lock()
	marks[name] = time.Now()
	mu.Unlock()
}

func End(name string) time.Duration {
	mu.Lock()
	t, ok := marks[name]
	mu.Unlock()
	if !ok {
		return 0
	}
	return time.Since(t).Round(time.Millisecond)
}

// Clean hides the home folder and the user name in s.
func Clean(s string) string {
	mu.Lock()
	re, u := homeRe, uname
	mu.Unlock()
	if re != nil {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			if strings.HasSuffix(m, "/") || strings.HasSuffix(m, `\`) {
				return "~" + string(filepath.Separator)
			}
			return "~"
		})
	}
	if len(u) >= 3 {
		s = strings.ReplaceAll(s, u, "<user>")
	}
	return s
}

// Repo names a repo by the top folder it sits in and a hash of its path, so a log shows
// "~/code/…/repo-3f2a" instead of project or client folder names.
func Repo(path string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(path)))
	name := "repo-" + hex.EncodeToString(sum[:2])
	mu.Lock()
	h := home
	mu.Unlock()
	rel, err := filepath.Rel(h, path)
	if h == "" || err != nil || strings.HasPrefix(rel, "..") {
		return name
	}
	parts := strings.Split(rel, string(filepath.Separator))
	switch len(parts) {
	case 1:
		return filepath.Join("~", name)
	case 2:
		return filepath.Join("~", parts[0], name)
	}
	return filepath.Join("~", parts[0], "…", name)
}

// File describes a file without its contents: whether it exists and its size.
func File(path string) string {
	fi, err := os.Stat(path)
	switch {
	case err != nil:
		return Clean(path) + " (missing)"
	case fi.IsDir():
		return Clean(path) + " (folder)"
	}
	return fmt.Sprintf("%s (%s)", Clean(path), size(fi.Size()))
}

// Write saves the log as builderwrapped-debug-<time>.log in dir and returns its path.
func Write(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "builderwrapped-debug-"+started.Format("20060102-150405")+".log")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "builderwrapped debug log")
	fmt.Fprintln(w, "It holds counts, sizes, timings and errors. Your home folder shows as ~, your user")
	fmt.Fprintln(w, "name as <user> and repo names as short hashes. No prompt, command or code text.")
	fmt.Fprintln(w, "Read it before you share it.")
	fmt.Fprintln(w)
	mu.Lock()
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
	mu.Unlock()
	return path, w.Flush()
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// redactArgs keeps flags and drop values that name a person or a file.
func redactArgs(args []string) []string {
	out := slices.Clone(args)
	for i, a := range out {
		name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if name != "handle" {
			continue
		}
		if hasValue {
			out[i] = a[:strings.Index(a, "=")+1] + "<redacted>"
		} else if i+1 < len(out) {
			out[i+1] = "<redacted>"
		}
	}
	return out
}

func osVersion() string {
	run := func(name string, args ...string) string {
		b, err := exec.Command(name, args...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	switch runtime.GOOS {
	case "darwin":
		return "macOS " + run("sw_vers", "-productVersion")
	case "windows":
		return run("cmd", "/c", "ver")
	}
	if strings.Contains(os.Getenv("PREFIX"), "com.termux") {
		return "Android " + run("getprop", "ro.build.version.release") + " (Termux)"
	}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				return strings.Trim(v, `"`)
			}
		}
	}
	return runtime.GOOS
}

// terminal names the terminal and shell from environment variables only.
func terminal() string {
	var parts []string
	for _, k := range []string{"TERM_PROGRAM", "TERM", "WT_SESSION", "SHELL", "ComSpec", "MSYSTEM", "WSL_DISTRO_NAME", "TMUX"} {
		if v := os.Getenv(k); v != "" {
			if k == "WT_SESSION" || k == "TMUX" {
				v = "yes"
			}
			parts = append(parts, k+"="+filepath.Base(v))
		}
	}
	if os.Getenv("PSModulePath") != "" && runtime.GOOS == "windows" {
		parts = append(parts, "PowerShell modules present")
	}
	if len(parts) == 0 {
		return "unknown"
	}
	return strings.Join(parts, " ")
}
