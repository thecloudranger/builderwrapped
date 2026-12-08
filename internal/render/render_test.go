package render

import (
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

var update = flag.Bool("update", false, "rewrite golden files")

func fixture() *scan.Stats {
	return &scan.Stats{
		Year:          2026,
		Commits:       2152,
		ReposStarted:  82,
		Prompts:       7385,
		Tokens:        218694978,
		Models:        13,
		ActiveDays:    181,
		LongestStreak: 51,
		StreakStart:   "2026-09-26",
		StreakEnd:     "2026-11-15",
		Days:          map[string]int{"2026-04-07": 3, "2026-04-08": 40, "2026-06-01": 0, "2026-09-26": 12, "2026-10-10": 200, "2026-11-15": 7},
		ReposAlive:    23,
		Materials:     scan.Materials{Code: 703313, Docs: 353285, Data: 352342, Media: 1467},
		Labour: []scan.Labour{{Mode: "Building", Sessions: 39, Hours: 238.8}, {Mode: "Research", Sessions: 2, Hours: 8},
			{Mode: "Testing", Sessions: 21, Hours: 158.2}, {Mode: "Planning", Sessions: 19, Hours: 1.8}},
		Exploded: scan.Wreckage{DiskFree: 6.9e9, DiskTotal: 494e9, RiskyCommands: 464, UsageLimits: 2, NodeModules: 15, AbsolutelyRight: 25, RightInWork: 21, Vented: 123},
		Harnesses: []scan.HarnessUse{
			{Name: "Claude Code", Prompts: 7018, Models: []scan.ModelUse{{Harness: "Claude Code", Model: "claude-opus-5-5", Tokens: 156843451}}},
			{Name: "OpenCode", Prompts: 228, Models: []scan.ModelUse{{Harness: "OpenCode", Model: "deepseek-v4.1-flash", Tokens: 24437296}}},
			{Name: "Codex", Prompts: 139, Models: []scan.ModelUse{{Harness: "Codex", Model: "gpt-5.6-sol", Tokens: 5075023}}},
		},
		Months: []scan.Month{
			{Month: "2026-04", Commits: 88, Prompts: 283, Confidence: "measured"},
			{Month: "2026-05", Commits: 320, Prompts: 609, Confidence: "measured"},
			{Month: "2026-06", Commits: 333, Prompts: 982, Confidence: "rebuilt"},
			{Month: "2026-07", Commits: 4, Prompts: 71, Confidence: "rebuilt"},
			{Month: "2026-10", Commits: 573, Prompts: 1459, Confidence: "measured"},
		},
	}
}

// TestGolden pins each sheet's SVG. After an intended change, inspect the sheet and
// run go test ./internal/render -update.
func TestGolden(t *testing.T) {
	for name, draw := range map[string]func(*scan.Stats, Opts) string{"vibes": Vibes, "diary": Diary, "plumbing": Plumbing, "exploded": Exploded, "cover": Cover, "bom": BillOfMaterials} {
		got := draw(fixture(), Opts{Handle: "@tester"})
		path := filepath.Join("testdata", name+".golden.svg")
		if *update {
			os.MkdirAll("testdata", 0o755)
			os.WriteFile(path, []byte(got), 0o644)
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run go test ./internal/render -update)", err)
		}
		if got != string(want) {
			i := 0
			for i < min(len(got), len(want)) && got[i] == want[i] {
				i++
			}
			t.Errorf("%s SVG changed at byte %d (got %q, want %q); inspect and run with -update if intended",
				name, i, got[i:min(i+40, len(got))], want[i:min(i+40, len(want))])
		}
		if err := xml.Unmarshal([]byte(got), new(struct{})); err != nil {
			t.Errorf("%s is not well-formed XML: %v", name, err)
		}
	}
}

func TestVibesNamesTopModelPerHarness(t *testing.T) {
	svg := Vibes(fixture(), Opts{})
	for _, want := range []string{"7,385", "prompts across 3 coding harnesses", "Opus 5.5", "DeepSeek V4.1", "GPT-5.6 Sol", "219M", "13", "51 days", "×25", "1 of 6", "OpenCode, Codex"} {
		if !strings.Contains(svg, want) {
			t.Errorf("vibes sheet missing %q", want)
		}
	}
}

func TestDiaryLightsTheStreak(t *testing.T) {
	svg := Diary(fixture(), Opts{})
	for _, want := range []string{">181</tspan> days this year.", "51 days in a row", "from Sep 26 to Nov 15", "3 of 6",
		`class="cell s" style="--n:268;--k:0"`, // Sep 26 is day 268 and the streak's first
		`fill-opacity="0.75"><title>Apr 8: 40`} {
		if !strings.Contains(svg, want) {
			t.Errorf("diary missing %q", want)
		}
	}
	if n := strings.Count(svg, `class="cell`); n != 365 {
		t.Errorf("%d day cells, want 365", n)
	}
}

func TestExplodedReportsWreckage(t *testing.T) {
	svg := Exploded(fixture(), Opts{})
	for _, want := range []string{">6.9<tspan", ">GB</tspan>", "left on a 494 GB disk on wrap day", ">59<", "of 82 new repos", ">464<", "Demolition crew", "Scaffolder", "123", "6 of 6"} {
		if !strings.Contains(svg, want) {
			t.Errorf("exploded sheet missing %q", want)
		}
	}
}

func TestVerdictTakesFirstMatchingTrade(t *testing.T) {
	st := fixture()
	st.Exploded.RiskyCommands = 0
	st.ReposStarted, st.ReposAlive = 10, 9               // not a scaffolder
	if got := tradeFor(st).name; got != "Site foreman" { // three harnesses
		t.Errorf("verdict = %q, want Site foreman", got)
	}
	st.Harnesses = st.Harnesses[:1]
	if got := tradeFor(st).name; got != "Bricklayer" { // 51-day streak
		t.Errorf("verdict = %q, want Bricklayer", got)
	}
}

func TestModelName(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-5":     "Opus 5.5",
		"claude-sonnet-4-6":   "Sonnet 4.6",
		"claude-opus-5":       "Opus 5",
		"gpt-5.6-sol":         "GPT-5.6 Sol",
		"gpt-6.1-sol":         "GPT-6.1 Sol",
		"deepseek-v4.1-flash": "DeepSeek V4.1 Flash",
	} {
		if got := ModelName(id); got != want {
			t.Errorf("ModelName(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestPlumbingIsValidAndHonest(t *testing.T) {
	svg := Plumbing(fixture(), Opts{Handle: "@tester"})
	for _, want := range []string{"2,152", "commits since April, across 82 new repos", "@tester", "4 of 6"} {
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
			rest := strings.NewReplacer("http://www.w3.org/2000/svg", "", xIntent, "", linkedInShare, "").Replace(line)
			if strings.Contains(rest, bad) {
				t.Errorf("story references the network: %s", strings.TrimSpace(line))
			}
		}
	}
	if !strings.Contains(html, "with 0 tokens") {
		t.Error("story should say it was drawn with 0 tokens")
	}
	for _, loads := range []string{`src="http`, `url(http`, `fetch(`, `XMLHttpRequest`} {
		if strings.Contains(html, loads) {
			t.Errorf("story loads from the network: %s", loads)
		}
	}
	if !strings.Contains(html, `class="wait sheet sheet-plumbing"`) {
		t.Error("story should hold the animation until the sheet is in view")
	}
}

func TestEveryStockDrawsEverySheet(t *testing.T) {
	st := fixture()
	for _, stock := range Stocks() {
		for name, svg := range Files(st, Opts{Stock: stock}) {
			if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
				t.Errorf("%s on %s is not well-formed: %v", name, stock, err)
			}
		}
	}
	// One stock recolors every sheet: on night, each sheet's paper is navy.
	for name, svg := range Files(st, Opts{Stock: "night"}) {
		if !strings.Contains(svg, `fill="`+navy+`"/>`) {
			t.Errorf("%s on night stock has no navy paper", name)
		}
	}
}

func TestReceiptExplainsTradesAndCounts(t *testing.T) {
	story := Story(fixture(), Opts{})
	for _, want := range []string{"How the site inspector picks your trade", `<tr class="yours"><td>Demolition crew`, "also fits", "4 said to you, 21 inside commands", "Venting", "123 prompts"} {
		if !strings.Contains(story, want) {
			t.Errorf("receipt missing %q", want)
		}
	}
}

func TestCoverIsSheetZero(t *testing.T) {
	svg := Cover(fixture(), Opts{})
	for _, want := range []string{`viewBox="0 0 1200 675"`, "0 of 6", "builderwrapped.com", ">builderwrapped<", ">2026<",
		">7,385<", ">prompts<", ">2,152<", ">commits<", ">82<", ">new repos<", ">6.9 GB<", ">disk left<", ">rebuilt month<"} {
		if !strings.Contains(svg, want) {
			t.Errorf("cover missing %q", want)
		}
	}
	if strings.Contains(svg, "were deleted") {
		t.Error("the cover can't know transcripts were deleted, only that they're gone")
	}
}

func TestBillOfMaterialsListsMaterialsAndLabour(t *testing.T) {
	svg := BillOfMaterials(fixture(), Opts{})
	for _, want := range []string{">1.4M<", "hours of agent labour", "407", ">703K<", ">1,467<", ">239<", ">hours<", "39 sessions", "Planning", "5 of 6"} {
		if !strings.Contains(svg, want) {
			t.Errorf("bill of materials missing %q", want)
		}
	}
}

func TestMachinesAppearsOnlyForSeveralMachines(t *testing.T) {
	st := fixture()
	if strings.Contains(Story(st, Opts{}), "sheet-machines") {
		t.Error("one machine should get no machines sheet")
	}
	st.Machines = []scan.Machine{
		{Label: "Mac", Prompts: 7000, Commits: 2000, Repos: 80, Harnesses: []string{"Claude Code", "Codex"}},
		{Label: "Android (Termux)", Prompts: 385, Commits: 152, Repos: 6, Harnesses: []string{"Claude Code"}},
	}
	st.SharedCommits = 40
	svg := Machines(st, Opts{})
	for _, want := range []string{">2<", "machines, one builder", "Android (Termux)", ">7,000<", ">152<", "6 repos", "40 commits", "6 of 7"} {
		if !strings.Contains(svg, want) {
			t.Errorf("machines sheet missing %q", want)
		}
	}
	if !strings.Contains(Exploded(st, Opts{}), "7 of 7") {
		t.Error("what exploded should be the last of seven with a machines sheet")
	}
}

func TestVibesSaysNotMeasuredInsteadOfZero(t *testing.T) {
	st := fixture()
	st.Tokens, st.Models, st.Exploded.AbsolutelyRight = 0, 0, 0
	for i := range st.Months {
		st.Months[i].Confidence = scan.Rebuilt
	}
	svg := Vibes(st, Opts{})
	for _, want := range []string{"no token", "logs left", "needs"} {
		if !strings.Contains(svg, want) {
			t.Errorf("vibes on a rebuilt year should say %q", want)
		}
	}
	if strings.Contains(svg, "×0") {
		t.Error("vibes shows ×0 for a count it couldn't measure")
	}
}

func TestNewSheets(t *testing.T) {
	st := fixture()
	if shiftsReady(st) {
		t.Error("shift log needs 14 active days of dates; the fixture has 6")
	}
	load, total := weekdayLoad(st)
	if total != 262 || busiestWeekday(load) != 5 { // 2026-10-10 (200) is a Saturday
		t.Errorf("weekday load %v total %d", load, total)
	}
	if got := storyLine(getLocale("en"), st, "shifts"); got != "Busiest on Saturdays." {
		t.Errorf("story line %q", got)
	}
	for d := 1; d <= 14; d++ {
		st.Days[fmt.Sprintf("2026-01-%02d", d)] = 0
	}
	if !shiftsReady(st) {
		t.Error("shift log should be ready with 20 dates")
	}
	if !crewReady(st) || crew(st)[0].Model != "claude-opus-5-5" {
		t.Errorf("crew %+v", crew(st))
	}
	st.Harnesses = st.Harnesses[:2]
	if crewReady(st) {
		t.Error("crew needs three models")
	}
}

func TestSitesNote(t *testing.T) {
	st := fixture()
	st.Machines = []scan.Machine{{Label: "a"}, {Label: "b"}}
	st.SharedCommits = 1
	if got := Machines(st, Opts{}); !strings.Contains(got, "1 commit was on both") || !strings.Contains(got, "counts once.") {
		t.Error("two-machine note wrong")
	}
}

func TestBillOfMaterialsTable(t *testing.T) {
	st := fixture()
	st.Labour[0].Hours = 3052
	got := BillOfMaterials(st, Opts{})
	for _, want := range []string{"Bill of materials", ">Item<", ">Qty<", ">3,052<", ">hours<"} {
		if !strings.Contains(got, want) {
			t.Errorf("bill missing %q", want)
		}
	}
}

// TestLocales checks every locale against English: same keys, the same fmt verbs in
// the same number, valid direction, and fonts that exist.
func TestLocales(t *testing.T) {
	en := getLocale("en")
	verbs := regexp.MustCompile(`%(\[\d\])?[sd]`)
	for _, code := range Langs() {
		l := getLocale(code)
		if l.Dir != "ltr" && l.Dir != "rtl" {
			t.Errorf("%s: dir %q", code, l.Dir)
		}
		for k, v := range en.S {
			got, ok := l.S[k]
			if !ok {
				if !strings.HasSuffix(k, ".one") { // languages without plurals leave .one out
					t.Errorf("%s: missing %q", code, k)
				}
				continue
			}
			if a, b := len(verbs.FindAllString(v, -1)), len(verbs.FindAllString(got, -1)); a != b {
				t.Errorf("%s: %q has %d placeholders, English has %d", code, k, b, a)
			}
		}
		for k := range l.S {
			if _, ok := en.S[k]; !ok {
				t.Errorf("%s: %q is not an English key", code, k)
			}
		}
		for _, f := range l.Fonts {
			if _, err := fontFS.ReadFile("fonts/" + f.File); err != nil {
				t.Errorf("%s: font %s: %v", code, f.File, err)
			}
		}
	}
}

// TestEveryLocaleDraws renders every sheet in every locale and checks nothing is left
// as a raw key or a broken fmt verb.
func TestEveryLocaleDraws(t *testing.T) {
	st := fixture()
	st.Machines = []scan.Machine{{Label: "Mac", Prompts: 1}, {Label: "Fold", Prompts: 1}}
	st.SharedCommits = 3
	for d := 1; d <= 20; d++ {
		st.Days[fmt.Sprintf("2026-02-%02d", d)] = d
	}
	raw := regexp.MustCompile(`>[a-z]+(\.[a-z_A-Z]+)+<|%!`)
	for _, code := range Langs() {
		for _, svg := range append(Sheets(st, Opts{Lang: code}), Cover(st, Opts{Lang: code})) {
			if m := raw.FindString(strings.ReplaceAll(svg, ">builderwrapped.com<", "")); m != "" {
				t.Errorf("%s: %s", code, m)
			}
		}
	}
}

func TestWeekendFollowsTheWorkingWeek(t *testing.T) {
	st := fixture()
	// 2026-12-04 is a Friday, 2026-12-06 a Sunday.
	st.Days = map[string]int{"2026-12-04": 30, "2026-12-06": 10, "2026-12-07": 60}
	for i := 0; i < 14; i++ {
		st.Days[fmt.Sprintf("2026-03-%02d", i+2)] += 0
	}
	if svg := Shifts(st, Opts{}); !strings.Contains(svg, ">10%<") {
		t.Errorf("sat-sun: want 10%% (Sunday only)")
	}
	if svg := Shifts(st, Opts{Weekend: "fri-sat"}); !strings.Contains(svg, ">30%<") {
		t.Errorf("fri-sat: want 30%% (Friday only)")
	}
	if WeekendFor("Asia/Riyadh") != "fri-sat" || WeekendFor("Asia/Dubai") != "sat-sun" || WeekendFor("") != "sat-sun" {
		t.Error("WeekendFor: Riyadh is Fri-Sat, Dubai and unknown are Sat-Sun")
	}
}

func TestCountsOfOneAreSingular(t *testing.T) {
	st := fixture()
	st.Exploded.NodeModules, st.Exploded.UsageLimits, st.Exploded.Vented = 1, 1, 1
	svg := Exploded(st, Opts{})
	for _, want := range []string{">repo still carrying", ">usage limit hit", ">prompt where you"} {
		if !strings.Contains(svg, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func sitesFixture() *scan.Stats {
	st := fixture()
	st.Sites = []scan.Site{
		{Name: "client-app", Days: 9, Months: [12]int{9: 4, 10: 5}, Lull: 3},
		{Name: "side-project", Days: 6, Months: [12]int{1: 2, 2: 2, 9: 2}, Lull: 150, LullFrom: "2026-03-10", LullTo: "2026-08-07", Comebacks: 2},
		{Name: "dotfiles", Days: 3, Months: [12]int{4: 3}, Lull: 2},
	}
	return st
}

func TestSitesHidesRepoNamesUnlessAsked(t *testing.T) {
	st := sitesFixture()
	svg := Sites(st, Opts{})
	for _, want := range []string{"You kept coming back.", ">150<", "repo A", "repo B", "150 DAYS", "2×", "6 of 7"} {
		if !strings.Contains(svg, want) {
			t.Errorf("sites sheet missing %q", want)
		}
	}
	if strings.Contains(svg, "client-app") {
		t.Error("repo names must not appear unless RepoNames is set")
	}
	if !strings.Contains(Sites(st, Opts{RepoNames: true}), "side-project") {
		t.Error("RepoNames should name the repos")
	}
	if !strings.Contains(Exploded(st, Opts{}), "7 of 7") {
		t.Error("what exploded should stay last, after the sites sheet")
	}
}

func TestSitesNeedsAComeback(t *testing.T) {
	st := sitesFixture()
	st.Sites[1].Lull = 10
	if strings.Contains(Story(st, Opts{}), "sheet-sites") {
		t.Error("no break of two weeks or more: no sites sheet")
	}
}

func TestStoryLetsSheetsLeaveTheSet(t *testing.T) {
	page := Story(sitesFixture(), Opts{})
	for _, want := range []string{"data-in-set", "data-names-toggle", `data-sheet-of="{n} of {of}"`, "<svg hidden data-names "} {
		if !strings.Contains(page, want) {
			t.Errorf("story page missing %q", want)
		}
	}
}
