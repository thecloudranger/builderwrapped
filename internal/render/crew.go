package render

import (
	"fmt"
	"sort"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// crewRows is how many models the crew sheet lists by name.
const crewRows = 9

// crew is every model with tokens, across harnesses, most tokens first.
func crew(st *scan.Stats) []scan.ModelUse {
	var out []scan.ModelUse
	for _, h := range st.Harnesses {
		for _, m := range h.Models {
			if m.Tokens > 0 {
				out = append(out, m)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tokens > out[j].Tokens })
	return out
}

// crewReady: a ranking needs at least three to rank.
func crewReady(st *scan.Stats) bool { return len(crew(st)) >= 3 }

// Crew draws the crew roster: the models that did the work, ranked by tokens, each
// with the harness it ran in.
func Crew(st *scan.Stats, o Opts) string {
	s := newSheet("crew", o)
	all := crew(st)
	top := s.hero(heroText{label: storyLine(st, "crew"), number: fmt.Sprint(len(all)),
		caption: "models on the crew, ranked by tokens"})

	rows := all[:min(len(all), crewRows)]
	const rowH, stampR = 46, 18
	x0, x1 := margin, W-margin
	barX, barW := x0+470, 220
	s.line(x0, top, x1, top, 2)
	for i, m := range rows {
		y := top + 14 + i*rowH
		mid := y + rowH/2
		s.text(x0, mid+12, 32, "display", 900, fmt.Sprint(i+1), `opacity=".6"`)
		cx := x0 + 62
		s.f(`<circle cx="%d" cy="%d" r="%d" fill="%s" stroke="%s" stroke-width="2"/>`, cx, mid, stampR, s.ink, s.ink)
		s.icon(m.Harness, cx, mid, stampR, s.bg)
		name := ModelName(m.Model)
		s.text(cx+36, mid+11, fitSize(name, barX-cx-56, 32), "display", 700, name)
		w := float64(barW) * float64(m.Tokens) / float64(rows[0].Tokens)
		fill := s.ink
		if i == 0 {
			fill = s.accent
		}
		s.f(`<rect class="grow" style="--i:%d" x="%d" y="%d" width="%.1f" height="16" fill="%s"/>`, i, barX, mid-8, max(w, 2), fill)
		s.text(x1, mid+12, 32, "display", 700, short(m.Tokens), `text-anchor="end"`)
		s.line(x0, y+rowH, x1, y+rowH, 1)
	}
	if more := len(all) - len(rows); more > 0 {
		s.text(x0, top+14+len(rows)*rowH+40, 24, "body", 400, fmt.Sprintf("and %d more", more), `opacity=".8"`)
	}
	return s.close(st, o, "agent token logs")
}
