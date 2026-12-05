package render

import (
	"fmt"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// BillOfMaterials draws the parts list for the year: what the commits added, by
// material, and what the agent sessions were spent on, by trade of work.
func BillOfMaterials(st *scan.Stats, o Opts) string {
	s := newSheet("bom", o)
	m := st.Materials
	lines := m.Code + m.Docs + m.Data
	var hours float64
	for _, l := range st.Labour {
		hours += l.Hours
	}
	top := s.hero(heroText{label: "Bill of materials", number: short(int64(lines)),
		caption: fmt.Sprintf("lines added across %s commits, with %s hours of agent labour", commaInt(st.Commits), commaInt(int(hours+.5)))})

	const gutter = 60
	colW := (W - 2*margin - gutter) / 2
	s.schedule(margin, top, colW, "Materials", []lineItem{
		{"Code", short(int64(m.Code)), "lines", float64(m.Code)},
		{"Docs", short(int64(m.Docs)), "lines", float64(m.Docs)},
		{"Config and data", short(int64(m.Data)), "lines", float64(m.Data)},
		{"Media", commaInt(m.Media), "images, video and fonts", -1},
	})
	var labour []lineItem
	for _, l := range st.Labour {
		labour = append(labour, lineItem{l.Mode, fmt.Sprintf("%.0f h", l.Hours), plural(l.Sessions, "session"), l.Hours})
	}
	s.schedule(margin+colW+gutter, top, colW, "Labour", labour)
	return s.close(st, o, "git history and agent session logs")
}

// lineItem is one row of a schedule. A negative amount draws no bar: it is counted
// in a different unit from the rest of its column.
type lineItem struct {
	name, qty, unit string
	amount          float64
}

// schedule draws a titled parts list: each row a name, a quantity and its unit, and
// a bar against the column's largest amount.
func (s *sheet) schedule(x, y, w int, title string, items []lineItem) {
	const rowH, barH = 88, 14
	s.text(x, y+34, 34, "display", 700, title)
	s.line(x, y+50, x+w, y+50, 2)
	most := 0.0
	for _, it := range items {
		most = max(most, it.amount)
	}
	for i, it := range items {
		ry := y + 50 + 16 + i*rowH
		s.text(x, ry+26, 25, "body", 600, it.name)
		s.text(x+w, ry+28, 40, "display", 700, it.qty, `text-anchor="end"`)
		s.text(x, ry+50, 18, "body", 400, it.unit, `opacity=".7"`)
		if it.amount < 0 || most == 0 {
			continue
		}
		s.f(`<rect x="%d" y="%d" width="%d" height="%d" fill="none" stroke="%s" stroke-width="1.5" opacity=".5"/>`, x, ry+62, w, barH, s.ink)
		s.f(`<rect class="grow" style="--i:%d" x="%d" y="%d" width="%.1f" height="%d" fill="%s"/>`, i, x, ry+62, float64(w)*it.amount/most, barH, s.accent)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%s %ss", commaInt(n), word)
}
