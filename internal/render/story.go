package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// page is one sheet of the story. A sheet appears only when the year has the data
// to draw it honestly; otherwise it is left out and named as skipped.
type page struct {
	id, title string
	draw      func(*scan.Stats, Opts) string
	ready     func(*scan.Stats) bool
}

// pages is the story in reading order. A sheet's number ("2 of 4") is its place here.
// It is a function, not a variable, because each sheet asks it for its own number.
func pages() []page {
	return []page{
		{"vibes", "The vibes", Vibes, func(st *scan.Stats) bool { return st.Prompts > 0 }},
		{"diary", "Site diary", Diary, func(st *scan.Stats) bool { return st.ActiveDays > 0 }},
		{"plumbing", "The plumbing", Plumbing, func(st *scan.Stats) bool { return st.Commits > 0 }},
		{"exploded", "What exploded", Exploded, func(*scan.Stats) bool { return true }},
	}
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
	n := 0
	for _, p := range pages() {
		n++
		if p.ready(st) {
			files[fmt.Sprintf("%d-%s.svg", n, p.id)] = p.draw(st, o)
		}
	}
	return files
}

// sheetNumber is a sheet's place in the story, counted from 1.
func sheetNumber(id string) int {
	for i, p := range pages() {
		if p.id == id {
			return i + 1
		}
	}
	return 0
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
<style>
%s  *{box-sizing:border-box;margin:0}
  html{background:%s;color:%s;font-family:"Instrument Sans",system-ui,-apple-system,"Segoe UI",sans-serif}
  body{min-height:100vh}
  header{max-width:1100px;margin:0 auto;padding:28px 24px 0;display:flex;justify-content:space-between;align-items:baseline;gap:16px}
  header b,h2{font-family:"Big Shoulders Display","Arial Narrow",sans-serif;letter-spacing:-.01em}
  header b{font-size:28px}
  header span{opacity:.75;font-size:14px}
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
  .receipt .yours td{color:%s;font-weight:600}
</style>
</head>
<body>
<header><b>builderwrapped</b><span>%s</span></header>
<main>
`, st.Year, FontFaceCSS(), navy, chalk, hivis, html.EscapeString(Receipt(st)))
	for _, svg := range append([]string{Cover(st, o)}, Sheets(st, o)...) {
		// Hold each sheet's animation until it scrolls into view.
		b.WriteString(strings.Replace(svg, `class="sheet `, `class="wait sheet `, 1))
		b.WriteString("\n")
	}
	writeReceipt(&b, st)
	b.WriteString(`</main>
<script>
  const io = new IntersectionObserver(es => es.forEach(e => {
    if (e.isIntersecting) { e.target.classList.remove("wait"); io.unobserve(e.target); }
  }), { threshold: .25 });
  document.querySelectorAll(".sheet").forEach(s => io.observe(s));
</script>
</body>
</html>
`)
	return b.String()
}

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
	fmt.Fprintf(b, "<p><b>\u201cYou\u2019re absolutely right\u201d</b> appears %s times in agent replies: %s said to you, %s inside commands, files and thinking the agent wrote.</p>",
		commaInt(w.AbsolutelyRight), commaInt(w.AbsolutelyRight-w.RightInWork), commaInt(w.RightInWork))
	fmt.Fprintf(b, "<p><b>Venting</b> counts prompts with swearing or phrases like \u201cI told you\u201d and \u201cstill not working\u201d, matched against a word list on your machine. English only for now: %s prompts.</p>", commaInt(w.Vented))
	b.WriteString("<p><b>Usage limits</b> join limit notices in Claude Code transcripts, the /rate-limit-options command in its prompt log and Codex limit windows at 100%; hits within the same hour count once. Transcripts Claude Code has deleted take their notices with them.</p>")
	b.WriteString("<p><b>Risky commands</b> are rm -rf, git reset --hard and force pushes, from your shell history and from the commands agents ran.</p>")
	fmt.Fprintf(b, `<p class="dim">Prompt and code text never leave the scan: only counts and timestamps are kept. %s</p></section>`, e(Receipt(st)))
}

func listOr(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}
