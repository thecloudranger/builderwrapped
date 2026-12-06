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
	l := s.loc
	top := s.hero(heroText{label: storyLine(l, st, "bom"), number: short(int64(lines)),
		caption: l.t("bom.caption", commaInt(st.Commits), commaInt(int(hours+.5)))})

	materials := []bomRow{
		{l.t("bom.code"), "", short(int64(m.Code)), l.t("unit.lines"), float64(m.Code)},
		{l.t("bom.docs"), "", short(int64(m.Docs)), l.t("unit.lines"), float64(m.Docs)},
		{l.t("bom.data"), "", short(int64(m.Data)), l.t("unit.lines"), float64(m.Data)},
		{l.t("bom.media"), l.t("bom.media_note"), commaInt(m.Media), l.t("unit.files"), -1},
	}
	var labour []bomRow
	for _, lb := range st.Labour {
		labour = append(labour, bomRow{l.t("labour." + lb.Mode), l.n("sessions", lb.Sessions, commaInt(lb.Sessions)), commaInt(int(lb.Hours + .5)), l.t("unit.hours"), lb.Hours})
	}
	s.bomTable(top, materials, labour)
	return s.close(st, o, l.t("source.bom"))
}

// bomRow is one line of the bill: what, a note, how much and in what unit. The
// largest amount in each part of the bill is set in the accent.
type bomRow struct {
	item, note, qty, unit string
	amount                float64
}

// bomTable draws the bill the way a drawing set does: a boxed grid with item numbers,
// description, quantity and unit, materials first, then labour under a heavier rule.
func (s *sheet) bomTable(top int, parts ...[]bomRow) {
	const titleH, headH, rowH = 52, 40, 40
	x0, x1 := margin, W-margin
	cols := []int{x0, x0 + 78, x0 + 560, x0 + 740, x1} // item, description, qty, unit
	l := s.loc
	s.text(x0, top+34, 34, "display", 700, l.t("bom.title"))
	y := top + titleH
	nrows := 0
	for _, p := range parts {
		nrows += len(p)
	}
	bottom := y + headH + nrows*rowH
	s.rect(x0, y, x1-x0, bottom-y, "none", 3)
	for _, c := range cols[1 : len(cols)-1] {
		s.line(c, y, c, bottom, 1)
	}
	const pad = 14
	for i, h := range []string{l.t("bom.col_item"), l.t("bom.col_desc"), l.t("bom.col_qty"), l.t("bom.col_unit")} {
		x, anchor := cols[i]+pad, ""
		if i == 2 {
			x, anchor = cols[3]-pad, `text-anchor="end"`
		}
		s.text(x, y+27, 20, "body", 600, h, anchor, `opacity=".75"`)
	}
	y += headH
	s.line(x0, y, x1, y, 3)
	n := 0
	for pi, p := range parts {
		if pi > 0 && len(p) > 0 {
			s.line(x0, y, x1, y, 3)
		}
		most := 0.0
		for _, r := range p {
			most = max(most, r.amount)
		}
		for ri, r := range p {
			n++
			if ri > 0 {
				s.line(x0, y, x1, y, 1)
			}
			base := y + rowH/2 + 9
			qty := `text-anchor="end"`
			if r.amount > 0 && r.amount == most {
				qty += ` fill="` + s.accent + `"`
			}
			s.text(cols[0]+pad, base, 24, "display", 700, fmt.Sprint(n))
			// The item, then its note in small type after it. Measured, not a tspan, so
			// right-to-left text can't reorder the two.
			s.text(cols[1]+pad, base, 23, "body", 600, r.item)
			if r.note != "" {
				s.text(cols[1]+pad+int(ems(r.item, .56)*23)+12, base, 19, "body", 400, r.note, `opacity=".7"`)
			}
			s.text(cols[3]-pad, base+2, 30, "display", 700, r.qty, qty)
			s.text(cols[3]+pad, base, 21, "body", 400, r.unit)
			y += rowH
		}
	}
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
