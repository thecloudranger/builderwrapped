package render

import (
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

var update = flag.Bool("update", false, "rewrite golden files")

func fixture() *scan.Stats {
	return &scan.Stats{
		Year:         2026,
		Commits:      2152,
		ReposStarted: 82,
		Months: []scan.Month{
			{Month: "2026-04", Commits: 88, Prompts: 283, Confidence: "measured"},
			{Month: "2026-05", Commits: 320, Prompts: 609, Confidence: "measured"},
			{Month: "2026-06", Commits: 333, Prompts: 982, Confidence: "rebuilt"},
			{Month: "2026-07", Commits: 4, Prompts: 71, Confidence: "rebuilt"},
			{Month: "2026-10", Commits: 573, Prompts: 1459, Confidence: "measured"},
		},
	}
}

func TestPlumbingGolden(t *testing.T) {
	got := Plumbing(fixture(), Opts{Handle: "@tester"})
	path := filepath.Join("testdata", "plumbing.golden.svg")
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(path, []byte(got), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/render -update)", err)
	}
	if got != string(want) {
		t.Errorf("plumbing SVG changed; inspect and run with -update if intended")
	}
}

func TestPlumbingIsValidAndHonest(t *testing.T) {
	svg := Plumbing(fixture(), Opts{Handle: "@tester"})
	if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
		t.Fatalf("not well-formed XML: %v", err)
	}
	for _, want := range []string{"2,152", "commits since April, across 82 new repos", "@tester", "3 of 4"} {
		if !strings.Contains(svg, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Rebuilt months are hatched, measured months solid.
	if !strings.Contains(svg, `fill="url(#hatch)" stroke="#EAF0FB" stroke-width="3"><title>June: 333 commits (rebuilt from activity)`) {
		t.Error("June should be hatched")
	}
	if !strings.Contains(svg, `<title>April: 88 commits (measured)`) {
		t.Error("April should be marked measured")
	}
}

func TestStoryIsOffline(t *testing.T) {
	html := Story(fixture(), Opts{})
	for _, bad := range []string{"http://", "https://"} {
		for _, line := range strings.Split(html, "\n") {
			if strings.Contains(line, bad) && !strings.Contains(line, "www.w3.org/2000/svg") {
				t.Errorf("story references the network: %s", strings.TrimSpace(line))
			}
		}
	}
	if !strings.Contains(html, `class="wait sheet sheet-plumbing"`) {
		t.Error("story should hold the animation until the sheet is in view")
	}
}
