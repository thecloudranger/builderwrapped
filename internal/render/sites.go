package render

import (
	"fmt"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// maxSites is how many machines get a row of their own; the rest share one.
const maxSites = 4

// Sites draws the summary of a year read from several machines: each machine's
// prompts and commits, side by side. It appears only when there is more than one.
func Sites(st *scan.Stats, o Opts) string {
	s := newSheet("sites", o)
	var ms []scan.Machine
	l := s.loc
	ms = foldSites(l, st.Machines)
	top := s.hero(heroText{label: storyLine(l, st, "sites"), number: fmt.Sprint(len(st.Machines)), caption: l.t("sites.caption")})

	const gutter = 60
	colW := (W - 2*margin - gutter) / 2
	var prompts, commits []lineItem
	for _, m := range ms {
		prompts = append(prompts, lineItem{m.Label, commaInt(m.Prompts), harnessesOf(l, m), float64(m.Prompts)})
		commits = append(commits, lineItem{m.Label, commaInt(m.Commits), l.n("sites.repos", m.Repos, commaInt(m.Repos)), float64(m.Commits)})
	}
	s.schedule(margin, top, colW, l.t("sites.prompts"), prompts)
	s.schedule(margin+colW+gutter, top, colW, l.t("sites.commits"), commits)

	note := l.t("sites.note")
	if st.SharedCommits > 0 {
		key := "sites.shared_many"
		if len(st.Machines) == 2 {
			key = "sites.shared_both"
		}
		note = l.n(key, st.SharedCommits, commaInt(st.SharedCommits))
	}
	s.wrap(margin, top+50+16+len(ms)*88+44, 24, "body", 400, note, (W-2*margin)*19/(24*10))
	return s.close(st, o, l.t("source.sites"))
}

// foldSites keeps the busiest machines as they are and adds up the rest.
func foldSites(l *locale, ms []scan.Machine) []scan.Machine {
	if len(ms) <= maxSites {
		return ms
	}
	out := append([]scan.Machine(nil), ms[:maxSites-1]...)
	rest := scan.Machine{Label: l.t("sites.more", len(ms)-maxSites+1)}
	for _, m := range ms[maxSites-1:] {
		rest.Prompts += m.Prompts
		rest.Commits += m.Commits
		rest.Repos += m.Repos
	}
	return append(out, rest)
}

func harnessesOf(l *locale, m scan.Machine) string {
	if len(m.Harnesses) == 0 {
		return l.t("sites.no_harness")
	}
	return strings.Join(m.Harnesses, ", ")
}
