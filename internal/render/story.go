package render

import (
	"fmt"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Receipt is the one line that says how the story was made: here, in seconds, with no model.
func Receipt(st *scan.Stats) string {
	return fmt.Sprintf("Drawn on your machine in %.0fs with 0 tokens. Nothing here was uploaded.", max(st.ReadSeconds, 1))
}

// Story wraps the sheets in one offline HTML file: no network, no external assets.
func Story(st *scan.Stats, o Opts) string {
	pages := []string{Vibes(st, o), Diary(st, o), Plumbing(st, o)}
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
  header b{font-family:"Big Shoulders Display","Arial Narrow",sans-serif;font-size:28px;letter-spacing:-.01em}
  header span{opacity:.75;font-size:14px}
  main{display:grid;gap:56px;justify-items:center;padding:40px 24px 96px}
  .sheet{width:min(92vw,calc(88vh*1080/1350));height:auto;display:block;box-shadow:0 30px 70px rgba(0,0,0,.45)}
</style>
</head>
<body>
<header><b>builderwrapped</b><span>%s</span></header>
<main>
`, st.Year, FontFaceCSS(), navy, chalk, Receipt(st))
	for _, s := range pages {
		// Hold each sheet's animation until it scrolls into view.
		b.WriteString(strings.Replace(s, `class="sheet `, `class="wait sheet `, 1))
		b.WriteString("\n")
	}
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
