package render

import (
	"fmt"
	"html"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// siteRows is how many repos the sites sheet lists.
const siteRows = 8

// sitesReady is true when the year has a repo you left for a while and came back to.
func sitesReady(st *scan.Stats) bool {
	return len(st.Sites) >= 3 && longestLull(st.Sites).Lull >= scan.ComebackGap
}

// longestLull is the repo with the longest break before you came back to it.
func longestLull(ss []scan.Site) scan.Site {
	var best scan.Site
	for _, s := range ss {
		if s.Lull > best.Lull {
			best = s
		}
	}
	return best
}

// Sites draws the repos you kept coming back to: the longest break before a comeback,
// then the busiest repos, each a strip of twelve months. Repos are "repo A", "repo B"
// unless o.RepoNames is set.
func Sites(st *scan.Stats, o Opts) string {
	s := newSheet("sites", o)
	l := s.loc
	hero := longestLull(st.Sites)
	rows := siteList(st.Sites, hero)
	name := func(i int, site scan.Site) string {
		if !o.RepoNames || site.Name == "" {
			return l.t("sites.alias", l.list("sites.letters", i))
		}
		if r := []rune(site.Name); len(r) > 24 {
			return string(r[:23]) + "…"
		}
		return site.Name
	}
	heroName := ""
	comebacks := 0
	for i, r := range rows {
		if sameSite(r, hero) {
			heroName = name(i, r)
		}
	}
	for _, r := range st.Sites {
		comebacks = max(comebacks, r.Comebacks)
	}

	// The layout is drawn left to right; right-to-left languages get its mirror image,
	// months running from the right. start and end place text by its left and right
	// edge in the left-to-right layout.
	rtl := l.rtl()
	mx := func(x int) int {
		if rtl {
			return W - x
		}
		return x
	}
	start := func(x, y, size int, font string, weight int, str string, attrs ...string) {
		if rtl {
			attrs = append(attrs, `text-anchor="end"`)
		}
		s.text(mx(x), y, size, font, weight, str, attrs...)
	}
	end := func(x, y, size int, font string, weight int, str string, attrs ...string) {
		if !rtl {
			attrs = append(attrs, `text-anchor="end"`)
		}
		s.text(mx(x), y, size, font, weight, str, attrs...)
	}
	span := func(x1, x2 int) (int, int) { return min(mx(x1), mx(x2)), max(mx(x1), mx(x2)) }

	label := storyLine(l, st, "sites")
	start(margin, 160, fitBold(label, W-2*margin, 45), "display", 700, label)

	// The longest break, measured like a drawing: a dimension line under the number.
	const numSize, unitSize = 250, 80
	num, unit := fmt.Sprint(hero.Lull), l.t("sites.days")
	if rtl { // the number at the right edge, the unit set apart to its left
		s.f(`<text x="%d" y="392" class="display hero" font-size="%d" font-weight="900" text-anchor="end">%s</text>`, W-margin+6, numSize, num)
		s.text(W-margin+6-int(numberEms(num)*numSize)-22, 392, unitSize, "display", 900, unit, `text-anchor="end"`)
	} else {
		s.f(`<text x="%d" y="392" class="display hero" font-size="%d" font-weight="900">%s<tspan dx="22" font-size="%d" letter-spacing=".01em">%s</tspan></text>`,
			margin-6, numSize, num, unitSize, html.EscapeString(unit))
	}
	numW := int(numberEms(num)*numSize) + 22 + int(ems(unit, .4)*unitSize)
	d1, d2 := span(margin, min(margin+numW, W-margin))
	s.dimension(d1, d2, 418, "", 11)
	// One line if it fits at 22px or more; a long translation takes two at 22px.
	caption, size := l.t("sites.caption"), 30
	per := func() int { return (W - 2*margin) * 19 / (size * 10) }
	for size > 22 && len(wrapWords(caption, per())) > 1 {
		size--
	}
	y := 458
	for _, line := range wrapWords(caption, per()) {
		start(margin, y, size, "body", 400, line)
		y += size * 6 / 5
	}
	s.badge(margin, y-size/2, 26, heroName, true, rtl)

	// Three figures under the hero.
	figs := []fact{
		{fmt.Sprint(st.ReposStarted), l.t("sites.started")},
		{fmt.Sprint(st.ReposAlive), l.t("sites.alive")},
		{fmt.Sprintf("%d×", comebacks), l.t("sites.comebacks")},
	}
	for i, f := range figs {
		x := margin + i*295
		start(x, 604, 74, "display", 900, f.value)
		// A label gets two lines in its column; a longer one is set smaller until it fits.
		colW, size := 280, 24
		for size > 16 && len(wrapWords(f.label, colW*19/(size*10))) > 2 {
			size -= 2
		}
		for j, line := range wrapWords(f.label, colW*19/(size*10)) {
			start(x, 640+j*size*6/5, size, "body", 400, line)
		}
	}
	s.line(margin, 676, W-margin, 676, 2)

	// The list: a badge, twelve months shaded by days with commits, and the day count.
	start(margin, 720, 30, "display", 700, l.t("sites.list"))
	end(W-margin, 720, 21, "body", 400, l.t("sites.list_note"), `opacity=".8"`)
	const x0, cw, gap, ch = 420, 40, 4, 30
	cell := func(k int) int { // left edge of month k's cell, after mirroring
		x := x0 + k*(cw+gap)
		if rtl {
			return W - x - cw
		}
		return x
	}
	end(W-margin, 754, 20, "display", 700, l.t("sites.total"), `opacity=".8"`)
	for k := 0; k < 12; k++ {
		s.text(cell(k)+cw/2, 754, 20, "display", 700, l.list("months.letters", k), `text-anchor="middle"`, `opacity=".8"`)
	}
	most := 1
	for _, r := range rows {
		for _, m := range r.Months {
			most = max(most, m)
		}
	}
	y = 766
	n := 0
	for i, r := range rows {
		isHero := sameSite(r, hero)
		s.badge(margin, y+2, 20, name(i, r), isHero, rtl)
		for k, m := range r.Months {
			x := cell(k)
			n++
			if m > 0 {
				s.f(`<rect class="cell" style="--n:%d" x="%d" y="%d" width="%d" height="%d" fill="%s" fill-opacity="%.2f"><title>%s: %d</title></rect>`,
					n*3, x, y+4, cw, ch, s.ink, .3+.7*float64(m)/float64(most), html.EscapeString(l.list("months.short", k)), m)
			} else {
				s.f(`<rect x="%d" y="%d" width="%d" height="%d" fill="none" stroke="%s" stroke-opacity=".3" stroke-width="1.5"/>`, x, y+4, cw, ch, s.ink)
			}
		}
		if isHero && hero.Lull > 0 {
			a, z := month(hero.LullFrom), month(hero.LullTo)
			if z > a+1 { // the break spans whole empty months: measure it on the row
				g1, g2 := span(x0+(a+1)*(cw+gap)+2, x0+z*(cw+gap)-gap-2)
				s.dimension(g1, g2, y+19, l.t("sites.gap", hero.Lull), 9)
			}
		}
		end(W-margin, y+28, 24, "display", 700, l.t("sites.days_short", r.Days))
		y += 40
	}
	if more := len(st.Sites) - len(rows); more > 0 {
		start(margin, y+30, 22, "body", 400, l.n("sites.more", more, commaInt(more)), `opacity=".8"`)
	}
	return s.close(st, o, l.t("source.sites"))
}

func sameSite(a, b scan.Site) bool {
	return a.Name == b.Name && a.LullFrom == b.LullFrom && a.Days == b.Days
}

// siteList is the busiest repos, with the one holding the longest break always on it.
func siteList(ss []scan.Site, hero scan.Site) []scan.Site {
	rows := append([]scan.Site(nil), ss[:min(siteRows, len(ss))]...)
	if len(rows) == 0 || hero.Days == 0 {
		return rows
	}
	for _, r := range rows {
		if sameSite(r, hero) {
			return rows
		}
	}
	return append(rows[:len(rows)-1], hero)
}

func month(day string) int {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return 0
	}
	return int(t.Month()) - 1
}

// dimension draws an architect's dimension line from x1 to x2: end ticks, slashes,
// and a label knocked out of the middle of the line.
func (s *sheet) dimension(x1, x2, y int, label string, tick int) {
	s.line(x1, y, x2, y, 2)
	for _, x := range []int{x1, x2} {
		s.line(x, y-tick, x, y+tick, 2)
		s.line(x-6, y+6, x+6, y-6, 3)
	}
	if label == "" {
		return
	}
	w := int(ems(label, .5)*20) + 18
	m := (x1 + x2) / 2
	s.f(`<rect x="%d" y="%d" width="%d" height="24" fill="%s"/>`, m-w/2, y-12, w, s.bg)
	s.text(m, y+7, 20, "display", 700, label, `text-anchor="middle"`)
}

// badge sets a repo name on a solid tag so it reads as a name, not as text. The
// featured repo takes the paper's accent. x is the tag's left edge, or its right edge
// counted from the right when rtl.
func (s *sheet) badge(x, y, size int, label string, featured, rtl bool) {
	fill, ink := s.ink, s.bg
	if featured {
		fill, ink = s.accent, navy
	}
	w := int(ems(label, .56)*float64(size)) + 22
	rx := x
	if rtl {
		rx = W - x - w
	}
	s.f(`<rect x="%d" y="%d" width="%d" height="%d" rx="6" fill="%s"/>`, rx, y, w, size+14, fill)
	s.text(rx+w/2, y+size+3, size, "body", 600, label, `text-anchor="middle"`, `fill="`+ink+`"`)
}
