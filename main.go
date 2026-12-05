// builderwrapped: your year as an AI builder, rebuilt from what's on your machine.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"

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
	case "scan":
		scanCmd(args)
	case "wrap":
		wrapCmd(args)
	default:
		fmt.Fprintf(os.Stderr, "builderwrapped: unknown command %q (try: builderwrapped, builderwrapped scan --json)\n", cmd)
		os.Exit(2)
	}
}

type common struct {
	year  *int
	home  *string
	roots *string
}

func commonFlags(fs *flag.FlagSet) common {
	return common{
		year:  fs.Int("year", time.Now().Year(), "year to count"),
		home:  fs.String("home", "", "home folder to read (default: yours)"),
		roots: fs.String("roots", "", "extra comma-separated folders that hold git repos"),
	}
}

func (c common) options() scan.Options {
	h := *c.home
	if h == "" {
		h, _ = os.UserHomeDir()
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
	fs.Parse(args)
	if *asJSON {
		st, err := scan.Run(c.options())
		if err != nil {
			fail(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(st)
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
	machine := fs.String("machine", "", `name for this computer in a merged year (default: "Mac", "Linux", "Android (Termux)"...)`)
	var adds files
	fs.Var(&adds, "add", "another machine's builderwrapped-<year>.json to add to this year (repeat for more)")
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
	isTTY := term.IsTerminal(int(os.Stdout.Fd())) && !*plain && os.Getenv("TERM") != "dumb"

	pre := preflight.Run(o.Home, outDir)
	if !pre.OK() {
		if isTTY {
			fmt.Println(ui.Header(o.Year) + "\n" + ui.Preflight(pre))
		} else {
			ui.Plain(os.Stdout, o.Year, pre, func(func(string), func(scan.Source)) (*scan.Stats, string, error) {
				return nil, "", fmt.Errorf("preflight failed")
			})
		}
		os.Exit(1)
	}

	if !slices.Contains(render.Stocks(), *stock) {
		fail(fmt.Errorf("unknown stock %q: pick one of %s", *stock, strings.Join(render.Stocks(), ", ")))
	}
	ro := render.Opts{Handle: *handle, Stock: *stock}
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
		facts, _ := json.MarshalIndent(st, "", " ")
		if err := os.WriteFile(filepath.Join(outDir, fmt.Sprintf("builderwrapped-%d.json", st.Year)), facts, 0o644); err != nil {
			return nil, "", err
		}
		if len(others) > 0 {
			if st, err = scan.Merge(st, others...); err != nil {
				return nil, "", err
			}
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
		opened = cmd.Start() == nil
	}
	ui.Done(os.Stdout, path, opened, !isTTY)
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
	fmt.Fprintln(os.Stderr, "builderwrapped:", err)
	os.Exit(1)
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
