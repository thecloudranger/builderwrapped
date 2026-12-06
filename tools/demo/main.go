// Command demo draws the made-up year shown on the website, with the same code the
// binary uses, so the site's sheets always match what people get:
//
//	go run ./tools/demo site/demo
//
// Every number is invented. Nothing here comes from a real machine.
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/render"
	"github.com/thecloudranger/builderwrapped/internal/scan"
)

func main() {
	out := "site/demo"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	st := year()
	o := render.Opts{Handle: "@a.builder", Stock: "mixed"}
	if len(os.Args) > 2 { // go run ./tools/demo <out> <lang>: a preview of the demo year in another language
		o.Lang = os.Args[2]
	}
	must(os.MkdirAll(filepath.Join(out, "sheets"), 0o755))
	must(os.WriteFile(filepath.Join(out, "index.html"), []byte(demoHeader(render.Story(st, o))), 0o644))
	for name, svg := range render.Files(st, o) {
		must(os.WriteFile(filepath.Join(out, "sheets", name), []byte(svg), 0o644))
	}
	fmt.Println("demo year written to", out)
}

// year invents a believable builder's 2026: a slow start, a spring of new repos, a
// summer dip, an autumn streak. Transcripts cover April onward; earlier months are
// rebuilt from the prompt log, git and shell, as they would be on a real machine.
func year() *scan.Stats {
	r := rand.New(rand.NewPCG(2026, 12))
	monthly := []struct{ prompts, commits, repos int }{
		{40, 12, 1}, {95, 31, 2}, {210, 88, 6}, {380, 164, 9}, {520, 241, 11}, {610, 198, 7},
		{170, 52, 2}, {440, 177, 5}, {690, 263, 8}, {810, 301, 6}, {760, 288, 4}, {230, 61, 1},
	}
	st := &scan.Stats{Year: 2026, GeneratedAt: "2026-12-05T21:00:00Z", Days: map[string]int{}}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, m := range monthly {
		conf := scan.Rebuilt
		if i >= 3 {
			conf = scan.Measured
		}
		st.Months = append(st.Months, scan.Month{
			Month: fmt.Sprintf("2026-%02d", i+1), Prompts: m.prompts, Commits: m.commits, ReposStarted: m.repos,
			Launches: map[string]int{"Claude Code": m.prompts / 9, "Codex": m.prompts / 40}, Confidence: conf,
		})
		st.Prompts += m.prompts
		st.Commits += m.commits
		st.ReposStarted += m.repos
		// Spread the month over its days; quieter months have more days off.
		first := time.Date(2026, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
		days := first.AddDate(0, 1, -1).Day()
		if i == 11 {
			days = 5 // the year so far
		}
		for d := 0; d < days; d++ {
			if r.Float64() < 0.35-float64(m.prompts)/3000 {
				continue
			}
			st.Days[first.AddDate(0, 0, d).Format("2006-01-02")] = (m.prompts+m.commits)/days + r.IntN(20)
		}
	}
	// One long autumn streak, every day lit.
	for d := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC); !d.After(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		if st.Days[d.Format("2006-01-02")] == 0 {
			st.Days[d.Format("2006-01-02")] = 18 + r.IntN(30)
		}
	}
	st.ActiveDays = len(st.Days)
	st.LongestStreak, st.StreakStart, st.StreakEnd = 50, "2026-09-14", "2026-11-02"
	st.BusiestDay, st.BusiestDayN = "2026-10-21", 96
	st.FirstActive = start.AddDate(0, 0, 6).Format("2006-01-02")
	for h, n := range []int{60, 31, 12, 4, 1, 0, 0, 9, 88, 301, 412, 455, 260, 371, 466, 489, 421, 300, 190, 240, 330, 352, 290, 160} {
		st.HourCounts[h] = n
	}
	st.ReposAlive = 14
	st.Harness = "Claude Code"
	st.Harnesses = []scan.HarnessUse{
		{Name: "Claude Code", Prompts: 4410, Tokens: 141_000_000, Models: []scan.ModelUse{
			{Harness: "Claude Code", Model: "claude-opus-5-5", Tokens: 118_000_000},
			{Harness: "Claude Code", Model: "claude-sonnet-5-5", Tokens: 14_000_000},
			{Harness: "Claude Code", Model: "claude-haiku-5-5", Tokens: 6_000_000},
			{Harness: "Claude Code", Model: "claude-fable-5-2", Tokens: 3_000_000}}},
		{Name: "Codex", Prompts: 361, Tokens: 19_500_000, Models: []scan.ModelUse{
			{Harness: "Codex", Model: "gpt-5.6-sol", Tokens: 16_000_000},
			{Harness: "Codex", Model: "gpt-5.6-mini", Tokens: 3_500_000}}},
		{Name: "OpenCode", Prompts: 184, Tokens: 8_200_000, Models: []scan.ModelUse{
			{Harness: "OpenCode", Model: "deepseek-v4.1-flash", Tokens: 5_000_000},
			{Harness: "OpenCode", Model: "glm-5", Tokens: 2_100_000},
			{Harness: "OpenCode", Model: "kimi-k3", Tokens: 1_100_000}}},
	}
	st.Tokens, st.Models = 168_700_000, 9
	st.Launches = map[string]int{"Claude Code": 549, "Codex": 122, "OpenCode": 31}
	st.Materials = scan.Materials{Code: 214_600, Docs: 61_300, Data: 38_900, Media: 412}
	st.Labour = []scan.Labour{{Mode: "Building", Sessions: 212, Hours: 401.5}, {Mode: "Research", Sessions: 38, Hours: 44.2},
		{Mode: "Testing", Sessions: 96, Hours: 131.8}, {Mode: "Planning", Sessions: 57, Hours: 23.4}}
	st.Exploded = scan.Wreckage{DiskFree: 38e9, DiskTotal: 512e9, DiskMachine: "Mac", RiskyCommands: 47, UsageLimits: 9,
		NodeModules: 23, AbsolutelyRight: 64, RightInWork: 19, Vented: 88}
	st.Machines = []scan.Machine{{Label: "Mac", Prompts: st.Prompts, Commits: st.Commits, Repos: 41,
		Harnesses: []string{"Claude Code", "Codex", "OpenCode"}, DiskFree: 38e9, DiskTotal: 512e9}}
	st.Sources = []scan.Source{
		{Name: "Claude Code prompt log", Found: true, From: "2026-01-07", To: "2026-12-05", Items: 4410},
		{Name: "Codex sessions", Found: true, From: "2026-03-02", To: "2026-12-04", Items: 361},
		{Name: "OpenCode database", Found: true, From: "2026-06-11", To: "2026-11-28", Items: 184},
		{Name: "Shell history", Found: true, From: "2026-01-07", To: "2026-12-05", Items: 702},
		{Name: "Git repos", Found: true, From: "2026-01-09", To: "2026-12-05", Items: 41},
		{Name: "Agent token logs", Found: true, From: "2026-04-01", To: "2026-12-05", Items: 403},
	}
	return st
}

// demoHeader swaps the story's header, which tells someone their own year was drawn on
// their machine, for one that says this year is made up and links back to the site.
func demoHeader(story string) string {
	re := regexp.MustCompile(`<header><b>builderwrapped</b><span>[^<]*</span></header>`)
	if !re.MatchString(story) {
		must(fmt.Errorf("the story's header changed; update demoHeader"))
	}
	meta := `<meta property="og:type" content="website">` +
		`<meta property="og:title" content="A demo builderwrapped year">` +
		`<meta property="og:description" content="Six drawings of a made-up builder's year. Install builderwrapped to draw yours, on your own machine.">` +
		`<meta property="og:url" content="https://builderwrapped.com/demo/">` +
		`<meta property="og:image" content="https://builderwrapped.com/og.png">` +
		`<meta property="og:image:width" content="1200"><meta property="og:image:height" content="675">` +
		`<meta name="twitter:card" content="summary_large_image">` +
		`<meta name="twitter:image" content="https://builderwrapped.com/og.png">`
	story = strings.Replace(story, "</title>", "</title>"+meta, 1)
	// A back bar pinned to the top: the demo is a long page, and the way home must stay in view.
	back := `<style>.demoback{position:sticky;top:0;z-index:50;display:flex;align-items:center;gap:16px;` +
		`padding:12px max(20px,calc(50% - 560px));background:#0C1838;border-bottom:2px solid #FF5B14;font:600 16px/1.2 "Instrument Sans",system-ui,sans-serif}` +
		`.demoback a{color:#0C1838;background:#EAF0FB;padding:10px 16px;text-decoration:none;font-weight:700;white-space:nowrap}` +
		`.demoback a:hover,.demoback a:focus-visible{background:#FFD23F;outline:none}` +
		`.demoback span{color:#EAF0FB;opacity:.8}@media(max-width:560px){.demoback span{font-size:14px}}</style>` +
		`<nav class="demoback"><a href="../">← Back to builderwrapped</a><span>A demo year: the numbers are made up.</span></nav>`
	story = strings.Replace(story, "<body>", "<body>"+back, 1)
	if !strings.Contains(story, back) {
		must(fmt.Errorf("the story has no <body> tag; update demoHeader"))
	}
	return re.ReplaceAllLiteralString(story, `<header><b><a href="../" style="color:inherit;text-decoration:none">builderwrapped</a></b>`+
		`<span><a href="../#install" style="color:inherit">Install builderwrapped</a> to draw your own year.</span></header>`)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}
