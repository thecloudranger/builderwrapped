package render

import (
	"fmt"
	"strings"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// maxMachines is how many machines get a row of their own; the rest share one.
const maxMachines = 4

// Machines draws the summary of a year read from several machines: each machine's
// prompts and commits, side by side. It appears only when there is more than one.
func Machines(st *scan.Stats, o Opts) string {
	s := newSheet("machines", o)
	var ms []scan.Machine
	l := s.loc
	ms = foldMachines(l, st.Machines)
	top := s.hero(heroText{label: storyLine(l, st, "machines"), number: fmt.Sprint(len(st.Machines)), caption: l.t("machines.caption")})

	const gutter = 60
	colW := (W - 2*margin - gutter) / 2
	var prompts, commits []lineItem
	for _, m := range ms {
		prompts = append(prompts, lineItem{m.Label, commaInt(m.Prompts), harnessesOf(l, m), float64(m.Prompts)})
		commits = append(commits, lineItem{m.Label, commaInt(m.Commits), l.n("machines.repos", m.Repos, commaInt(m.Repos)), float64(m.Commits)})
	}
	s.schedule(margin, top, colW, l.t("machines.prompts"), prompts)
	s.schedule(margin+colW+gutter, top, colW, l.t("machines.commits"), commits)

	note := l.t("machines.note")
	if st.SharedCommits > 0 {
		key := "machines.shared_many"
		if len(st.Machines) == 2 {
			key = "machines.shared_both"
		}
		note = l.n(key, st.SharedCommits, commaInt(st.SharedCommits))
	}
	s.wrap(margin, top+50+16+len(ms)*88+44, 24, "body", 400, note, (W-2*margin)*19/(24*10))
	return s.close(st, o, l.t("source.machines"))
}

// foldMachines keeps the busiest machines as they are and adds up the rest.
func foldMachines(l *locale, ms []scan.Machine) []scan.Machine {
	if len(ms) <= maxMachines {
		return ms
	}
	out := append([]scan.Machine(nil), ms[:maxMachines-1]...)
	rest := scan.Machine{Label: l.t("machines.more", len(ms)-maxMachines+1)}
	for _, m := range ms[maxMachines-1:] {
		rest.Prompts += m.Prompts
		rest.Commits += m.Commits
		rest.Repos += m.Repos
	}
	return append(out, rest)
}

func harnessesOf(l *locale, m scan.Machine) string {
	if len(m.Harnesses) == 0 {
		return l.t("machines.no_harness")
	}
	return strings.Join(m.Harnesses, ", ")
}
