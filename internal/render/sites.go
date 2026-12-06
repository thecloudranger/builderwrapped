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
	ms := foldSites(st.Machines)
	top := s.hero(heroText{label: storyLine(st, "sites"), number: fmt.Sprint(len(st.Machines)), caption: "machines, one builder"})

	const gutter = 60
	colW := (W - 2*margin - gutter) / 2
	var prompts, commits []lineItem
	for _, m := range ms {
		prompts = append(prompts, lineItem{m.Label, commaInt(m.Prompts), harnessesOf(m), float64(m.Prompts)})
		commits = append(commits, lineItem{m.Label, commaInt(m.Commits), plural(m.Repos, "repo"), float64(m.Commits)})
	}
	s.schedule(margin, top, colW, "Prompts", prompts)
	s.schedule(margin+colW+gutter, top, colW, "Commits", commits)

	note := "Every sheet in this set adds the machines up."
	if st.SharedCommits > 0 {
		where, verb := "on more than one machine", "were"
		if len(st.Machines) == 2 {
			where = "on both machines"
		}
		if st.SharedCommits == 1 {
			verb = "was"
		}
		note = fmt.Sprintf("Every sheet adds the machines up. %s %s %s; each counts once.", plural(st.SharedCommits, "commit"), verb, where)
	}
	s.wrap(margin, top+50+16+len(ms)*88+44, 24, "body", 400, note, (W-2*margin)*19/(24*10))
	return s.close(st, o, "each machine's own builderwrapped scan")
}

// foldSites keeps the busiest machines as they are and adds up the rest.
func foldSites(ms []scan.Machine) []scan.Machine {
	if len(ms) <= maxSites {
		return ms
	}
	out := append([]scan.Machine(nil), ms[:maxSites-1]...)
	rest := scan.Machine{Label: fmt.Sprintf("%d more", len(ms)-maxSites+1)}
	for _, m := range ms[maxSites-1:] {
		rest.Prompts += m.Prompts
		rest.Commits += m.Commits
		rest.Repos += m.Repos
	}
	return append(out, rest)
}

func harnessesOf(m scan.Machine) string {
	if len(m.Harnesses) == 0 {
		return "no harness logs"
	}
	return strings.Join(m.Harnesses, ", ")
}
