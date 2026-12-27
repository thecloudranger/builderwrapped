// builderwrapped: your year as an AI builder, rebuilt from what's on your machine.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"golang.org/x/term"

	"github.com/thecloudranger/builderwrapped/internal/diag"
	"github.com/thecloudranger/builderwrapped/internal/preflight"
	"github.com/thecloudranger/builderwrapped/internal/render"
	"github.com/thecloudranger/builderwrapped/internal/scan"
	"github.com/thecloudranger/builderwrapped/internal/ui"
)

// version is set by the release build (-X main.version=...). A `go install ...@v0.1.0`
// build has no ldflags, so it falls back to the module version Go recorded.
var version = "dev"

func currentVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return version
}

func main() {
	// A crash still leaves a log the person can share.
	defer func() {
		if r := recover(); r != nil {
			diag.Printf("panic: %v\n%s", r, debug.Stack())
			fmt.Fprintf(os.Stderr, "builderwrapped crashed: %v\n", r)
			reportLog()
			os.Exit(3)
		}
	}()
	args := os.Args[1:]
	cmd := "wrap"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	if cmd == "wrap" && len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
		cmd = "version"
	}
	switch cmd {
	case "version":
		fmt.Println("builderwrapped", currentVersion())
	case "help":
		fmt.Print(helpText())
	case "scan":
		scanCmd(args)
	case "wrap":
		wrapCmd(args)
	default:
		fmt.Fprintf(os.Stderr, "builderwrapped: unknown command %q (try: builderwrapped --help)\n", cmd)
		os.Exit(2)
	}
}

type common struct {
	year  *int
	home  *string
	roots *string
	debug *bool
}

func commonFlags(fs *flag.FlagSet) common {
	return common{
		year:  fs.Int("year", time.Now().Year(), "year to count"),
		home:  fs.String("home", "", "home folder to read (default: yours)"),
		roots: fs.String("roots", "", "extra comma-separated folders that hold git repos"),
		debug: fs.Bool("debug", false, "save a debug log (counts, timings, errors; no prompt text) to share when something looks wrong"),
	}
}

func (c common) options() scan.Options {
	h := *c.home
	if h == "" {
		h, _ = os.UserHomeDir()
	}
	if logDir == "" {
		logDir = filepath.Join(h, "builderwrapped")
		diag.Start(currentVersion(), h, os.Args[1:])
	}
	o := scan.Options{Home: h, Year: *c.year}
	if *c.roots != "" {
		o.Roots = strings.Split(*c.roots, ",")
	}
	return o
}

// scanCmd prints the stats without drawing anything.
func scanCmd(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	c := commonFlags(fs)
	asJSON := fs.Bool("json", false, "print stats as JSON")
	fs.Usage = func() {
		out := fs.Output()
		fmt.Fprint(out, `builderwrapped scan: count your year and print the numbers. Draws nothing.

  builderwrapped scan           a short summary
  builderwrapped scan --json    every number, as JSON (the same as builderwrapped-<year>.json)

Options:
`)
		fs.PrintDefaults()
	}
	fs.Parse(args)
	if *asJSON {
		st, err := scan.Run(c.options())
		if err != nil {
			fail(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(st)
		if *c.debug {
			saveLog(os.Stderr)
		}
		return
	}
	o := c.options()
	if _, _, err := ui.Plain(os.Stdout, o.Year, preflight.Result{}, func(onStart func(string), onDone func(scan.Source)) (*scan.Stats, string, error) {
		o.OnStart, o.OnDone = onStart, onDone
		st, err := scan.Run(o)
		return st, "", err
	}); err != nil {
		fail(err)
	}
	if *c.debug {
		saveLog(os.Stdout)
	}
}

// wrapCmd is the default: preflight, read, draw the story, open it.
func wrapCmd(args []string) {
	fs := flag.NewFlagSet("builderwrapped", flag.ExitOnError)
	c := commonFlags(fs)
	out := fs.String("out", "", "folder for the story (default ~/builderwrapped)")
	noOpen := fs.Bool("no-open", false, "don't open the story in a browser")
	handle := fs.String("handle", "", "name on the title strip (default: your GitHub user from git config)")
	plain := fs.Bool("plain", false, "plain text output, no colors or animation")
	stock := fs.String("stock", "mixed", "paper for the sheets: "+strings.Join(render.Stocks(), ", "))
	lang := fs.String("lang", "en", "language on the cards: "+strings.Join(render.Langs(), ", ")+". English is the default; check the layout of any other")
	weekend := fs.String("weekend", render.WeekendFor(localZone()), "your weekend, for the share of work done on weekends: "+strings.Join(render.Weekends(), ", ")+", guessed from your time zone")
	repoNames := fs.Bool("repo-names", false, "name your repos on the sites sheet (default: repo A, repo B...); the story page can switch this too")
	machine := fs.String("machine", "", `name for this computer in a merged year (default: "Mac", "Linux", "Android (Termux)"...)`)
	var adds files
	fs.Var(&adds, "add", "another machine's builderwrapped-<year>.json to add to this year (repeat for more)")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), helpText())
		fs.PrintDefaults()
		fmt.Fprint(fs.Output(), "\nMore: https://builderwrapped.com\n")
	}
	fs.Parse(args)

	o := c.options()
	o.Machine = *machine
	others, err := adds.read()
	if err != nil {
		fail(err)
	}
	outDir := *out
	if outDir == "" {
		outDir = filepath.Join(o.Home, "builderwrapped")
	}
	logDir = outDir
	isTTY := term.IsTerminal(int(os.Stdout.Fd())) && !*plain && os.Getenv("TERM") != "dumb"
	if isTTY {
		ui.DetectBackground()
	}

	diag.Begin("preflight")
	pre := preflight.Run(o.Home, outDir)
	for _, ch := range pre.Checks {
		diag.Printf("preflight: %-14s %s  %s", ch.Name, [...]string{"ok", "skip", "FAIL"}[ch.Level], ch.Detail)
	}
	diag.Printf("preflight took %s", diag.End("preflight"))
	if !pre.OK() {
		if isTTY {
			lipgloss.Println(ui.Header(o.Year) + "\n" + ui.Preflight(pre))
		} else {
			ui.Plain(os.Stdout, o.Year, pre, func(func(string), func(scan.Source)) (*scan.Stats, string, error) {
				return nil, "", fmt.Errorf("preflight failed")
			})
		}
		reportLog()
		os.Exit(1)
	}

	if !slices.Contains(render.Stocks(), *stock) {
		fail(fmt.Errorf("unknown stock %q: pick one of %s", *stock, strings.Join(render.Stocks(), ", ")))
	}
	if !slices.Contains(render.Langs(), *lang) {
		fail(fmt.Errorf("unknown language %q: pick one of %s", *lang, strings.Join(render.Langs(), ", ")))
	}
	if !slices.Contains(render.Weekends(), *weekend) {
		fail(fmt.Errorf("unknown weekend %q: pick one of %s", *weekend, strings.Join(render.Weekends(), ", ")))
	}
	ro := render.Opts{Handle: *handle, Stock: *stock, Lang: *lang, Weekend: *weekend, RepoNames: *repoNames}
	if ro.Handle == "" {
		ro.Handle = defaultHandle()
	}
	work := func(onStart func(string), onDone func(scan.Source)) (*scan.Stats, string, error) {
		o.OnStart, o.OnDone = onStart, onDone
		st, err := scan.Run(o)
		if err != nil {
			return nil, "", err
		}
		// This machine's own year, before any merge: copy it to another machine and --add it there.
		diag.Printf("scan done in %.1fs: %d prompts, %d commits, %d active days", st.ReadSeconds, st.Prompts, st.Commits, st.ActiveDays)
		facts, _ := json.MarshalIndent(st, "", " ")
		if err := os.WriteFile(filepath.Join(outDir, fmt.Sprintf("builderwrapped-%d.json", st.Year)), facts, 0o644); err != nil {
			return nil, "", err
		}
		if len(others) > 0 {
			if st, err = scan.Merge(st, others...); err != nil {
				return nil, "", err
			}
			diag.Printf("merged %d other machine(s): %d prompts, %d commits in all", len(others), st.Prompts, st.Commits)
		}
		path := filepath.Join(outDir, fmt.Sprintf("builderwrapped-%d.html", st.Year))
		if err := os.WriteFile(path, []byte(render.Story(st, ro)), 0o644); err != nil {
			return nil, "", err
		}
		svgDir := filepath.Join(outDir, fmt.Sprintf("builderwrapped-%d", st.Year))
		if err := os.MkdirAll(svgDir, 0o755); err != nil {
			return nil, "", err
		}
		for name, svg := range render.Files(st, ro) {
			if err := os.WriteFile(filepath.Join(svgDir, name), []byte(svg), 0o644); err != nil {
				return nil, "", err
			}
		}
		diag.Printf("story: %s", diag.File(path))
		return st, path, nil
	}

	var path string
	if isTTY {
		_, path, err = ui.Run(os.Stdout, ui.Header(o.Year), ui.Preflight(pre), work)
	} else {
		_, path, err = ui.Plain(os.Stdout, o.Year, pre, work)
	}
	if err != nil {
		fail(err)
	}
	opened := false
	if !*noOpen && pre.Opener != nil {
		cmd := exec.Command(pre.Opener[0], append(pre.Opener[1:], path)...)
		err := cmd.Start()
		opened = err == nil
		diag.Printf("open with %s: %v", filepath.Base(pre.Opener[0]), errOrOK(err))
	}
	ui.Done(os.Stdout, path, opened, !isTTY)
	if *c.debug {
		saveLog(os.Stdout)
	}
}

// helpText is what --help and `builderwrapped help` print before the option list:
// what the tool does, the one command to start with, and what to try next.
func helpText() string {
	y := time.Now().Year()
	return fmt.Sprintf(`builderwrapped: your year with AI coding agents, drawn as a set of sheets.

It reads what Claude Code, Codex, OpenCode, Cursor and Antigravity leave on this computer,
plus your git and shell history. It keeps timestamps, counts and sizes. It scans prompts
and agent replies in memory to count a few phrases and keeps only the counts. It
never reads your code and makes no network calls.

Get started
  builderwrapped
      Reads this year (a few seconds to a minute) and opens your story in the
      browser. Save the sheets you like as PNG or video from that page and post
      them yourself. Nothing is posted for you.

Next steps
  Commits look low?      builderwrapped --roots ~/work,~/clients
                         (repos outside ~/code, ~/dev, ~/projects and similar)
  Name on the cards      builderwrapped --handle @you
  Another weekend        builderwrapped --weekend fri-sat
                         (guessed from your time zone; sat-sun almost everywhere)
  Another computer       run it there, copy its builderwrapped-%[1]d.json here, then
                         builderwrapped --add builderwrapped-%[1]d.json
  Different paper        builderwrapped --stock riso
  Another language       builderwrapped --lang ar   (ar, ja, ko, zh)
  Just the numbers       builderwrapped scan --json
  Something looks off    builderwrapped --debug
                         (saves a log with counts and errors, no prompt text)

Ask your coding agent
  npx skills add thecloudranger/builderwrapped
      Adds the builderwrapped skill to Claude Code, Codex, OpenCode, Cursor and
      others. Then ask "what did my year look like?" and it runs builderwrapped
      and explains each number, using only builderwrapped's output.

Where it writes (change with --out)
  ~/builderwrapped/builderwrapped-%[1]d.html   your story, with every sheet
  ~/builderwrapped/builderwrapped-%[1]d.json   the numbers
  ~/builderwrapped/builderwrapped-%[1]d/       each sheet as an SVG

Commands
  builderwrapped [wrap]   read the year and draw the story (the default)
  builderwrapped scan     print the numbers, draw nothing
  builderwrapped version  print the version
  builderwrapped help     show this

Options
`, y)
}

// localZone is the computer's IANA time zone name, such as "Asia/Riyadh", or "".
func localZone() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return strings.TrimPrefix(tz, ":")
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(l, "zoneinfo/"); i >= 0 {
			return l[i+len("zoneinfo/"):]
		}
	}
	if out, err := exec.Command("getprop", "persist.sys.timezone").Output(); err == nil { // Android (Termux)
		return strings.TrimSpace(string(out))
	}
	return ""
}

// defaultHandle uses github.user from git config, then user.name.
func defaultHandle() string {
	if out, err := exec.Command("git", "config", "--global", "github.user").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return "@" + s
		}
	}
	if out, err := exec.Command("git", "config", "--global", "user.name").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	return "builder"
}

func fail(err error) {
	diag.Printf("error: %v", err)
	fmt.Fprintln(os.Stderr, "builderwrapped:", err)
	reportLog()
	os.Exit(1)
}

// logDir is where debug logs go: the story's folder.
var logDir string

// saveLog writes the debug log and says where it is.
func saveLog(w io.Writer) {
	if logDir == "" {
		return
	}
	if path, err := diag.Write(logDir); err == nil {
		fmt.Fprintf(w, "Debug log: %s\n", path)
	} else {
		fmt.Fprintf(w, "Could not save the debug log: %v\n", err)
	}
}

// reportLog saves the log after something went wrong and asks for it.
func reportLog() {
	if logDir == "" {
		return
	}
	if path, err := diag.Write(logDir); err == nil {
		fmt.Fprintf(os.Stderr, "A debug log was saved to %s\nIf this looks wrong, share that file: it has counts and errors, no prompt text.\n", path)
	}
}

func errOrOK(err error) any {
	if err == nil {
		return "ok"
	}
	return err
}

// files collects repeated --add flags: other machines' saved years.
type files []string

func (f *files) String() string     { return strings.Join(*f, ",") }
func (f *files) Set(v string) error { *f = append(*f, v); return nil }

func (f files) read() ([]*scan.Stats, error) {
	var out []*scan.Stats
	for _, path := range f {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		st := new(scan.Stats)
		if err := json.Unmarshal(data, st); err != nil {
			return nil, fmt.Errorf("%s is not a builderwrapped year: %w", path, err)
		}
		out = append(out, st)
	}
	return out, nil
}
