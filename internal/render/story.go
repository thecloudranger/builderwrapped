package render

import (
	_ "embed"
	"fmt"
	"html"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// page is one sheet of the story. A sheet appears only when the year has the data
// to draw it honestly; otherwise it is left out and named as skipped.
type page struct {
	id, title string
	draw      func(*scan.Stats, Opts) string
	ready     func(*scan.Stats) bool
}

// pages is the story in reading order. A sheet's number ("2 of 8") is its place
// among the sheets the year has data for.
// It is a function, not a variable, because each sheet asks it for its own number.
func pages() []page {
	return []page{
		{"vibes", "The vibes", Vibes, func(st *scan.Stats) bool { return st.Prompts > 0 }},
		{"crew", "The crew", Crew, crewReady},
		{"diary", "Site diary", Diary, func(st *scan.Stats) bool { return st.ActiveDays > 0 }},
		{"shifts", "Shift log", Shifts, shiftsReady},
		{"plumbing", "The plumbing", Plumbing, func(st *scan.Stats) bool { return st.Commits > 0 }},
		{"bom", "Bill of materials", BillOfMaterials, func(st *scan.Stats) bool {
			m := st.Materials
			return m.Code+m.Docs+m.Data+m.Media > 0
		}},
		{"sites", "The sites", Sites, sitesReady},
		{"machines", "The machines", Machines, func(st *scan.Stats) bool { return len(st.Machines) > 1 }},
		{"exploded", "What exploded", Exploded, func(*scan.Stats) bool { return true }},
	}
}

// storyLine is the line at the top of a sheet. Read in order, the lines tell the year
// as one story, so each follows from the one before whichever sheets are skipped.
func storyLine(l *locale, st *scan.Stats, id string) string {
	if id == "shifts" {
		load, _ := weekdayLoad(st)
		return l.t("story.shifts", l.list("weekdays.plural", busiestWeekday(load)))
	}
	return l.t("story." + id)
}

// DeckSheet is one sheet of the story as the browser build shows it.
type DeckSheet struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	SVG   string `json:"svg"`
}

// Deck is the cover and every sheet the year has data for, in story order.
func Deck(st *scan.Stats, o Opts) []DeckSheet {
	out := []DeckSheet{{"cover", "Cover", Cover(st, o)}}
	for _, p := range pages() {
		if p.ready(st) {
			out = append(out, DeckSheet{p.id, p.title, p.draw(st, o)})
		}
	}
	return out
}

// Sheets draws every sheet the year has data for, in story order.
func Sheets(st *scan.Stats, o Opts) []string {
	var out []string
	for _, p := range pages() {
		if p.ready(st) {
			out = append(out, p.draw(st, o))
		}
	}
	return out
}

// Files names each standalone SVG: the cover, then the sheets, fonts embedded so each
// works alone in a README or a post.
func Files(st *scan.Stats, o Opts) map[string]string {
	o.EmbedFonts = true
	files := map[string]string{"0-cover.svg": Cover(st, o)}
	for _, p := range pages() {
		if p.ready(st) {
			n, _ := sheetNumber(st, p.id)
			files[fmt.Sprintf("%d-%s.svg", n, p.id)] = p.draw(st, o)
		}
	}
	return files
}

// sheetNumber is a sheet's place among the sheets drawn, counted from 1, and how
// many are drawn. The cover is sheet 0.
func sheetNumber(st *scan.Stats, id string) (n, of int) {
	for _, p := range pages() {
		if p.ready(st) {
			of++
			if p.id == id {
				n = of
			}
		}
	}
	return n, of
}

// Skipped names the sheets this year has no data for.
func Skipped(st *scan.Stats) []string {
	var out []string
	for _, p := range pages() {
		if !p.ready(st) {
			out = append(out, p.title)
		}
	}
	return out
}

// Receipt is the one line that says how the story was made: here, in seconds, with no model.
func Receipt(st *scan.Stats) string {
	return fmt.Sprintf("Drawn on your machine in %.0fs with 0 tokens. Nothing here was uploaded.", max(st.ReadSeconds, 1))
}

// Story wraps the sheets in one offline HTML file (no network, no external assets),
// followed by a receipt of where every number came from.
func Story(st *scan.Stats, o Opts) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Builder wrapped %d</title>
<style id="fonts">%s</style>
<style>
  *{box-sizing:border-box;margin:0}
  html{background:%s;color:%s;font-family:"Instrument Sans",system-ui,-apple-system,"Segoe UI",sans-serif}
  body{min-height:100vh}
  header{max-width:1100px;margin:0 auto;padding:28px 24px 0;display:flex;justify-content:space-between;align-items:baseline;gap:16px}
  header b,h2{font-family:"Big Shoulders Display","Arial Narrow",sans-serif;letter-spacing:-.01em}
  header b{font-size:28px}
  header span{opacity:.75;font-size:14px}
  .bar{max-width:1100px;margin:18px auto 0;padding:0 24px;display:flex;flex-wrap:wrap;gap:8px 20px;align-items:center;font-size:14px}
  .bar .hint{opacity:.7}
  .post{max-width:1100px;margin:18px auto 0;padding:0 24px;display:grid;gap:8px}
  .post label{font-size:14px;opacity:.85}
  .post textarea{width:100%%;min-height:260px;resize:vertical;font:15px/1.5 "Instrument Sans",system-ui,sans-serif;color:inherit;background:rgba(234,240,251,.06);border:1px solid rgba(234,240,251,.3);padding:12px 14px}
  .post textarea:focus-visible{outline:2px solid %[5]s;outline-offset:2px}
  .post div{display:flex;gap:12px;align-items:center;font-size:14px}
  button,.bar a{font:600 14px/1 "Instrument Sans",system-ui,sans-serif;color:inherit;background:none;border:1px solid rgba(234,240,251,.45);padding:9px 14px;cursor:pointer;text-decoration:none}
  button:hover,.bar a:hover{border-color:currentColor}
  button:focus-visible,.bar a:focus-visible{outline:2px solid %[5]s;outline-offset:2px}
  button[aria-pressed=true]{background:%[4]s;color:%[3]s;border-color:%[4]s}
  button:disabled{opacity:.6;cursor:progress}
  .group{display:flex;gap:6px;align-items:center}
  .plate{display:grid;gap:14px;justify-items:center}
  .tools{display:flex;gap:8px;flex-wrap:wrap;justify-content:center;align-items:center}
  .tools label{display:flex;gap:6px;align-items:center;font-size:14px;cursor:pointer}
  .sheet[hidden]{display:none}
  .plate.out .sheet{opacity:.3}
  .plate.out [data-act]{display:none}
  main{display:grid;gap:56px;justify-items:center;padding:40px 24px 96px}
  .sheet{width:min(92vw,calc(88vh*1080/1350));height:auto;display:block;box-shadow:0 30px 70px rgba(0,0,0,.45)}
  .sheet-cover{width:min(92vw,1100px)}
  .receipt{width:min(92vw,640px);font-size:15px;line-height:1.5}
  .receipt h2{font-size:32px;margin-bottom:12px}
  .receipt table{width:100%%;border-collapse:collapse;margin:12px 0 20px}
  .receipt td{padding:7px 0;border-bottom:1px solid rgba(234,240,251,.18);vertical-align:top}
  .receipt td+td{text-align:right;padding-left:16px}
  .receipt .dim{opacity:.6}
  .receipt p+p{margin-top:8px}
  .receipt h3{font-size:19px;margin:28px 0 4px}
  .receipt .yours td{color:%[5]s;font-weight:600}
</style>
</head>
<body>
<header><b>builderwrapped</b><span>%[6]s</span></header>
<nav class="bar" aria-label="Save and share">
  <span class="group" role="group" aria-label="Export size">Size <button data-size="post" aria-pressed="true">Post</button><button data-size="story" aria-pressed="false">Story 9:16</button></span>
  <span class="group" role="group" aria-label="The whole set">Whole set <button data-act="set-video">Video of the set</button><button data-act="set-pdf">LinkedIn carousel</button><button data-act="set-png">All images</button></span>
  <span class="group">%[7]s</span>
  <span class="hint">Save a sheet or the set, then attach it to your post. Nothing posts by itself.</span>
</nav>
<section class="post"><label for="summary">Your year as a post, ready to paste into WhatsApp, LinkedIn, X or anywhere. Edit it as you like.</label><textarea id="summary" spellcheck="true">%[9]s</textarea><div><button data-copy="summary">Copy text</button><span class="hint" aria-live="polite"></span></div></section>
<main data-year="%[1]d" data-paper="%[3]s" data-ink="%[4]s" data-accent="%[5]s" data-handle="%[10]s" data-site="builderwrapped.com" data-post="%[8]s">
`, st.Year, FontFaceCSS(o.Lang), navy, chalk, hivis, html.EscapeString(Receipt(st)), shareLinks(st), html.EscapeString(PostText(st)), html.EscapeString(SummaryText(st)), html.EscapeString(o.Handle))
	ids := []string{"cover"}
	for _, p := range pages() {
		if p.ready(st) {
			ids = append(ids, p.id)
		}
	}
	wait := func(svg string) string { return strings.Replace(svg, `class="sheet `, `class="wait sheet `, 1) }
	for i, svg := range append([]string{Cover(st, o)}, Sheets(st, o)...) {
		// Hold each sheet's animation until it scrolls into view. The sites sheet comes
		// twice, with repo names and without; the page shows one and exports that one.
		extra := ""
		if ids[i] == "sites" && hasRepoNames(st) {
			alt := o
			alt.RepoNames = !o.RepoNames
			other := strings.Replace(wait(alt.sitesSVG(st)), "<svg ", "<svg hidden ", 1)
			svg += other
			if !o.RepoNames { // the named one is the second
				svg = strings.Replace(svg, `<svg hidden `, `<svg hidden data-names `, 1)
			} else {
				svg = strings.Replace(svg, `<svg `, `<svg data-names `, 1)
			}
			checked := ""
			if o.RepoNames {
				checked = " checked"
			}
			extra = `<label><input type="checkbox" data-names-toggle` + checked + `> Show repo names</label>`
		}
		fmt.Fprintf(&b, `<figure class="plate" data-id="%[2]s" data-name="builderwrapped-%[1]d-%[2]s">%[3]s<div class="tools"><label><input type="checkbox" data-in-set checked> In the set</label>%[4]s<button data-act="png">Save PNG</button><button data-act="video">Save video</button><button data-act="share" hidden>Share</button></div></figure>`+"\n",
			st.Year, ids[i], wait(svg), extra)
	}
	writeReceipt(&b, st)
	b.WriteString(`</main>
<script>
  const io = new IntersectionObserver(es => es.forEach(e => {
    if (e.isIntersecting) { e.target.classList.remove("wait"); io.unobserve(e.target); }
  }), { threshold: .25 });
  document.querySelectorAll(".sheet").forEach(s => io.observe(s));
</script>
<script>
` + exportJS + `</script>
</body>
</html>
`)
	return b.String()
}

// hasRepoNames is true when the sites sheet can name repos: they were read on this
// machine, not added from another machine's file.
func hasRepoNames(st *scan.Stats) bool {
	for _, s := range st.Sites {
		if s.Name != "" {
			return true
		}
	}
	return false
}

func (o Opts) sitesSVG(st *scan.Stats) string { return Sites(st, o) }

//go:embed export.js
var exportJS string

// PostText is the suggested post: the year in one line and where it came from.
func PostText(st *scan.Stats) string {
	if st.NoGit {
		return fmt.Sprintf("My %d as an AI builder: %s prompts over %d days. Drawn in my own browser, no uploads, no AI calls. builderwrapped.com",
			st.Year, commaInt(st.Prompts), st.ActiveDays)
	}
	return fmt.Sprintf("My %d as an AI builder: %s prompts, %s commits, %d new repos. Rebuilt on my own machine, no AI calls. builderwrapped.com",
		st.Year, commaInt(st.Prompts), commaInt(st.Commits), st.ReposStarted)
}

// SummaryText is the longer post anyone can copy from the story page and paste into a
// feed: the year's numbers in plain sentences, a line per idea, then what made them and
// where to get it. A figure the year has no data for is left out rather than shown as zero.
func SummaryText(st *scan.Stats) string {
	var b strings.Builder
	para := func(lines ...string) {
		var keep []string
		for _, l := range lines {
			if l != "" {
				keep = append(keep, l)
			}
		}
		if len(keep) > 0 {
			b.WriteString(strings.Join(keep, " ") + "\n\n")
		}
	}
	fmt.Fprintf(&b, "My %d with AI coding agents, counted from the logs on my own laptop.\n\n", st.Year)

	// The work itself.
	head := fmt.Sprintf("%s prompts over %d days", commaInt(st.Prompts), st.ActiveDays)
	if st.LongestStreak > 1 {
		head += fmt.Sprintf(", with a %d-day streak", st.LongestStreak)
	}
	var git []string
	if st.Commits > 0 {
		git = append(git, commaInt(st.Commits)+" commits")
	}
	if st.ReposStarted > 0 {
		r := fmt.Sprintf("%d new repos", st.ReposStarted)
		if st.ReposAlive > 0 {
			r += fmt.Sprintf(" (%d still alive)", st.ReposAlive)
		}
		git = append(git, r)
	}
	gitLine := ""
	if len(git) > 0 {
		gitLine = "That turned into " + strings.Join(git, " and ") + "."
	}
	busiest := ""
	if t, err := time.Parse("2006-01-02", st.BusiestDay); err == nil && st.BusiestDayN > 0 {
		busiest = fmt.Sprintf("My busiest day was %d %s, with %s prompts.", t.Day(), monthName(int(t.Month())-1), commaInt(st.BusiestDayN))
	}
	para(head+".", gitLine, busiest)

	// Where the prompts went, and who did the work.
	var where []string
	hs := append([]scan.HarnessUse(nil), st.Harnesses...)
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].Prompts > hs[j].Prompts })
	for _, h := range hs {
		if h.Prompts > 0 {
			where = append(where, fmt.Sprintf("%s %s", commaInt(h.Prompts), h.Name))
		}
	}
	whereLine := ""
	if len(where) > 1 {
		whereLine = fmt.Sprintf("They went to %d harnesses: %s.", len(where), joinAnd(where))
	} else if len(where) == 1 {
		whereLine = "All of them in " + hs[0].Name + "."
	}
	crewLine := ""
	if c := crew(st); len(c) > 0 {
		var top []string
		for _, m := range c[:min(3, len(c))] {
			top = append(top, fmt.Sprintf("%s (%s tokens)", ModelName(m.Model), short(m.Tokens)))
		}
		crewLine = fmt.Sprintf("%d models did the work, %s tokens in and out. The top of the crew: %s.", len(c), short(st.Tokens), joinAnd(top))
	}
	para(whereLine, crewLine)

	// When.
	when := ""
	if load, total := weekdayLoad(st); total > 0 && st.Prompts > 0 {
		peak := 0
		for h, n := range st.HourCounts {
			if n > st.HourCounts[peak] {
				peak = h
			}
		}
		days := []string{"Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays", "Sundays"}
		when = fmt.Sprintf("Busiest on %s, busiest hour %02d:00, and %.0f%% of my prompts came after 10pm.", days[busiestWeekday(load)], peak, nightShare(st)*100)
	}
	para(when)

	// What exploded.
	w := st.Exploded
	var mess []string
	if w.AbsolutelyRight > 0 {
		mess = append(mess, fmt.Sprintf("My agents told me \"you're absolutely right\" %s times.", commaInt(w.AbsolutelyRight)))
	}
	if w.RiskyCommands > 0 {
		mess = append(mess, fmt.Sprintf("%s risky commands (rm -rf, reset --hard, force pushes).", commaInt(w.RiskyCommands)))
	}
	if w.UsageLimits > 0 {
		mess = append(mess, fmt.Sprintf("%d usage limits hit.", w.UsageLimits))
	}
	if w.Vented > 0 {
		mess = append(mess, fmt.Sprintf("%s prompts where I vented.", commaInt(w.Vented)))
	}
	para(mess...)
	para(fmt.Sprintf("The verdict on my year: %s.", tradeFor(st).name))

	if st.NoGit {
		b.WriteString("Drawn in my browser by builderwrapped. It reads the agents' logs in the tab, keeps only counts and timestamps, and nothing is uploaded. No AI calls either.\n\n")
	} else {
		b.WriteString("Drawn by builderwrapped on my own machine. It reads the logs coding agents leave on your laptop plus git and shell history, keeps only counts and timestamps, and nothing leaves the machine. No AI calls either.\n\n")
	}
	b.WriteString("Get yours at builderwrapped.com")
	return b.String()
}

// joinAnd lists items as "a, b and c".
func joinAnd(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// shareLinks open X and LinkedIn with the post typed in. They are plain links: the
// person attaches the saved sheet and presses Post themselves.
func shareLinks(st *scan.Stats) string {
	text := url.QueryEscape(PostText(st))
	return fmt.Sprintf(`<a href="%s%s" target="_blank" rel="noopener">Post on X</a><a href="%s%s" target="_blank" rel="noopener">Post on LinkedIn</a>`,
		xIntent, text, linkedInShare, text)
}

// The two places a share link may go; the story loads nothing from the network.
const (
	xIntent       = "https://x.com/intent/post?text="
	linkedInShare = "https://www.linkedin.com/feed/?shareActive=true&text="
)

// writeReceipt lists every source with its span, then which months were measured
// and which rebuilt, so anyone can check the posters against their own machine.
func writeReceipt(b *strings.Builder, st *scan.Stats) {
	e := html.EscapeString
	b.WriteString(`<section class="receipt"><h2>Where these numbers come from</h2><table>`)
	for _, s := range st.Sources {
		detail := `<span class="dim">not found</span>`
		if s.Found {
			detail = fmt.Sprintf("%s · %s to %s", commaInt(s.Items), e(s.From), e(s.To))
		}
		fmt.Fprintf(b, "<tr><td>%s</td><td>%s</td></tr>", e(s.Name), detail)
	}
	b.WriteString(`</table>`)
	var measured, rebuilt []string
	for i, m := range st.Calendar() {
		switch m.Confidence {
		case scan.Measured:
			measured = append(measured, monthName(i)[:3])
		case scan.Rebuilt:
			rebuilt = append(rebuilt, monthName(i)[:3])
		}
	}
	fmt.Fprintf(b, "<p><b>Measured</b> from agent token logs: %s.</p>", listOr(measured))
	fmt.Fprintf(b, "<p><b>Rebuilt</b> from prompt log, git and shell history, drawn hatched: %s.</p>", listOr(rebuilt))
	if skipped := Skipped(st); len(skipped) > 0 {
		fmt.Fprintf(b, "<p><b>Left out</b> for lack of data: %s.</p>", e(strings.Join(skipped, ", ")))
	}

	b.WriteString(`<h3>How the site inspector picks your trade</h3><p>Rules are checked in this order and the first you fit is yours. The others you fit are marked too.</p><table>`)
	yours := tradeFor(st).name
	for _, t := range trades {
		mark, class := "", ""
		switch {
		case t.name == yours:
			mark, class = "yours", ` class="yours"`
		case t.fits(st) && t.name != trades[len(trades)-1].name: // everyone fits the fallback
			mark = "also fits"
		}
		fmt.Fprintf(b, "<tr%s><td>%s: %s</td><td>%s</td></tr>", class, e(t.name), e(t.rule), mark)
	}
	b.WriteString(`</table>`)

	w := st.Exploded
	b.WriteString(`<h3>How the counts are made</h3>`)
	b.WriteString("<p><b>Materials</b> are lines your own commits added this year, sorted by file type: code (including HTML and CSS), docs (Markdown, text, PDFs) and config and data (JSON, YAML, CSV). Media counts image, video and font files. Lockfiles, node_modules, vendored and built files are left out, and no file counts for more than 5,000 lines in one commit, so a generated dataset can\u2019t outweigh the year.</p>")
	b.WriteString("<p><b>Labour</b> sorts each agent session in Claude Code and Codex by what the agent did most: editing files is building, web searches are research, test runs and browser checks are testing, and a session with none of those is planning. Hours are active time; gaps over 15 minutes are left out. Sessions whose logs were deleted are not counted.</p>")
	fmt.Fprintf(b, "<p><b>\u201cYou\u2019re absolutely right\u201d</b> appears %s times in agent replies: %s said to you, %s inside commands, files and thinking the agent wrote.</p>",
		commaInt(w.AbsolutelyRight), commaInt(w.AbsolutelyRight-w.RightInWork), commaInt(w.RightInWork))
	fmt.Fprintf(b, "<p><b>Venting</b> counts prompts with swearing or phrases like \u201cI told you\u201d and \u201cstill not working\u201d, matched against a word list on your machine. English only for now: %s prompts.</p>", commaInt(w.Vented))
	b.WriteString("<p><b>Usage limits</b> join limit notices in Claude Code transcripts, the /rate-limit-options command in its prompt log and Codex limit windows at 100%; hits within the same hour count once. Transcripts Claude Code has deleted take their notices with them.</p>")
	if len(st.Machines) > 1 {
		fmt.Fprintf(b, "<p><b>Machines</b>: %d, each read by its own builderwrapped and added here. A commit found on more than one machine counts once (%s this year), matched by a one-way hash of its id; the disk shown is the fullest.</p>",
			len(st.Machines), commaInt(st.SharedCommits))
	}
	b.WriteString("<p><b>Risky commands</b> are rm -rf, git reset --hard and force pushes, from your shell history and from the commands agents ran.</p>")
	fmt.Fprintf(b, `<p class="dim">Prompt and code text never leave the scan: only counts and timestamps are kept. %s</p></section>`, e(Receipt(st)))
}

func listOr(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}
