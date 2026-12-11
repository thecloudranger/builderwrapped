// Package ui is the terminal front end: a preflight list, live source progress and a
// summary card, styled with the builderwrapped palette. It falls back to plain text
// when stdout is not a terminal (an agent running it, or output piped to a file).
package ui

import (
	"fmt"
	"io"
	"strings"
	"time"

	"image/color"
	"os"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/thecloudranger/builderwrapped/internal/preflight"
	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Palette from design/tokens.css.
var (
	cCyan   = lipgloss.Color("#1D3FA8")
	cChalk  = lipgloss.Color("#EAF0FB")
	cNavy   = lipgloss.Color("#0C1838")
	cHivis  = lipgloss.Color("#FF5B14")
	cPink   = lipgloss.Color("#FF3D8B")
	cYellow = lipgloss.Color("#FFE14D")

	cDim  color.Color
	sSkip lipgloss.Style
	sDim  lipgloss.Style

	sBadge   = lipgloss.NewStyle().Background(cCyan).Foreground(cChalk).Bold(true).Padding(0, 1)
	sYear    = lipgloss.NewStyle().Background(cYellow).Foreground(cNavy).Bold(true).Padding(0, 1)
	sHead    = lipgloss.NewStyle().Bold(true).MarginTop(1)
	sOK      = lipgloss.NewStyle().Foreground(cYellow).SetString("✓")
	sFail    = lipgloss.NewStyle().Foreground(cHivis).SetString("✗")
	sName    = lipgloss.NewStyle().Width(24)
	sNum     = lipgloss.NewStyle().Width(8).Align(lipgloss.Right).Bold(true)
	sBig     = lipgloss.NewStyle().Bold(true).Foreground(cYellow)
	sCard    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(cCyan).Padding(0, 2).MarginTop(1)
	sPath    = lipgloss.NewStyle().Foreground(cPink).Underline(true)
	sSpinner = lipgloss.NewStyle().Foreground(cPink)
)

func init() { setDim(true) }

// setDim picks the dim grey for a light or dark terminal background.
func setDim(dark bool) {
	cDim = lipgloss.LightDark(dark)(lipgloss.Color("#5A6480"), lipgloss.Color("#7D89A8"))
	sSkip = lipgloss.NewStyle().Foreground(cDim).SetString("–")
	sDim = lipgloss.NewStyle().Foreground(cDim)
}

// DetectBackground asks the terminal whether its background is dark and picks the
// dim grey to match. Call it only when stdout is a terminal: it sends a query.
func DetectBackground() {
	setDim(lipgloss.HasDarkBackground(os.Stdin, os.Stdout))
}

// Header returns the title line.
func Header(year int) string {
	return sBadge.Render("builderwrapped") + sYear.Render(fmt.Sprint(year)) + "  " +
		sDim.Render("your year as built, read from this machine")
}

// Preflight renders the check list.
func Preflight(r preflight.Result) string {
	var b strings.Builder
	b.WriteString(sHead.Render("Preflight") + "\n")
	for _, c := range r.Checks {
		mark := sOK.String()
		switch c.Level {
		case preflight.Skip:
			mark = sSkip.String()
		case preflight.Fail:
			mark = sFail.String()
		}
		fmt.Fprintf(&b, "  %s %s %s\n", mark, sName.Render(c.Name), sDim.Render(c.Detail))
	}
	return b.String()
}

type startMsg string
type doneMsg scan.Source
type finishedMsg struct {
	stats *scan.Stats
	path  string
	err   error
}

// Work is what the UI runs while it draws: it scans, renders and writes the story,
// reporting progress through the hooks it is given.
type Work func(onStart func(string), onDone func(scan.Source)) (*scan.Stats, string, error)

type model struct {
	header, pre string
	spin        spinner.Model
	current     string
	done        []scan.Source
	started     time.Time
	finished    *finishedMsg
	opened      bool
}

func (m model) Init() tea.Cmd { return m.spin.Tick }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			return m, tea.Quit
		}
	case startMsg:
		m.current = string(msg)
	case doneMsg:
		m.done = append(m.done, scan.Source(msg))
		m.current = ""
	case finishedMsg:
		m.finished = &msg
		return m, tea.Quit
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString(m.header + "\n" + m.pre)
	b.WriteString(sHead.Render("Reading") + "\n")
	for _, s := range m.done {
		b.WriteString(sourceLine(s) + "\n")
	}
	if m.current != "" {
		fmt.Fprintf(&b, "  %s %s %s\n", m.spin.View(), sName.Render(m.current), sDim.Render("reading…"))
	}
	if m.finished != nil && m.finished.err == nil {
		b.WriteString(Summary(m.finished.stats, time.Since(m.started)))
	}
	return tea.NewView(b.String())
}

func sourceLine(s scan.Source) string {
	if !s.Found {
		return fmt.Sprintf("  %s %s %s", sSkip, sName.Render(s.Name), sDim.Render("nothing found"))
	}
	span := ""
	if s.From != "" {
		span = shortDate(s.From) + " → " + shortDate(s.To)
	}
	return fmt.Sprintf("  %s %s%s  %s", sOK, sName.Render(s.Name), sNum.Render(comma(s.Items)), sDim.Render(span))
}

// Summary is the card printed at the end: the year in five numbers and a month sparkline.
func Summary(st *scan.Stats, took time.Duration) string {
	cell := func(n, label string) string {
		return lipgloss.JoinVertical(lipgloss.Left, sBig.Render(n), sDim.Render(label))
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top,
		cell(comma(st.Prompts), "prompts"), "    ",
		cell(comma(st.Commits), "commits"), "    ",
		cell(comma(st.ReposStarted), "repos started"), "    ",
		cell(comma(st.ActiveDays), "active days"), "    ",
		cell(fmt.Sprintf("%d days", st.LongestStreak), "longest streak"),
	)
	return sCard.Render(row+"\n\n"+Sparkline(st)) + "\n" +
		sDim.Render(fmt.Sprintf("  read in %.1fs%s", took.Seconds(), machines(st))) + "\n"
}

// Sparkline draws commits per month. Measured months are bright, rebuilt months dim,
// the same rule the posters follow with solid and hatched bars.
func Sparkline(st *scan.Stats) string {
	blocks := []rune("▁▂▃▄▅▆▇█")
	cal := st.Calendar()
	max := 0
	for _, m := range cal {
		if m.Commits > max {
			max = m.Commits
		}
	}
	bright := lipgloss.NewStyle().Foreground(cYellow)
	var bar, labels strings.Builder
	for i, m := range cal {
		c := m.Commits
		ch := ' '
		if c > 0 && max > 0 {
			ch = blocks[(c*(len(blocks)-1)+max-1)/max]
		}
		s := sDim
		if m.Confidence == scan.Measured {
			s = bright
		}
		bar.WriteString(s.Render(strings.Repeat(string(ch), 2)) + " ")
		labels.WriteString(sDim.Render(string("JFMAMJJASOND"[i])+" ") + " ")
	}
	return bar.String() + "\n" + labels.String() + "\n" +
		sDim.Render("commits by month: ") + bright.Render("■ measured") + sDim.Render("  ■ rebuilt from activity")
}

// Run draws the interactive UI while work runs. It returns what work returned.
func Run(out io.Writer, header, pre string, work Work) (*scan.Stats, string, error) {
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(sSpinner))
	m := model{header: header, pre: pre, spin: sp, started: time.Now()}
	p := tea.NewProgram(m, tea.WithOutput(out), tea.WithInput(nil))
	go func() {
		st, path, err := work(
			func(n string) { p.Send(startMsg(n)) },
			func(s scan.Source) { p.Send(doneMsg(s)) },
		)
		p.Send(finishedMsg{st, path, err})
	}()
	final, err := p.Run()
	if err != nil {
		return nil, "", err
	}
	f := final.(model).finished
	if f == nil {
		return nil, "", fmt.Errorf("stopped")
	}
	return f.stats, f.path, f.err
}

// Plain runs work with simple line output, for agents and pipes.
func Plain(out io.Writer, year int, pre preflight.Result, work Work) (*scan.Stats, string, error) {
	fmt.Fprintf(out, "builderwrapped %d\n", year)
	if len(pre.Checks) > 0 {
		fmt.Fprintln(out, "\nPreflight")
	}
	for _, c := range pre.Checks {
		mark := map[preflight.Level]string{preflight.OK: "ok  ", preflight.Skip: "skip", preflight.Fail: "FAIL"}[c.Level]
		fmt.Fprintf(out, "  %s %-16s %s\n", mark, c.Name, c.Detail)
	}
	fmt.Fprintln(out, "\nReading")
	start := time.Now()
	st, path, err := work(func(string) {}, func(s scan.Source) {
		if s.Found {
			fmt.Fprintf(out, "  ok   %-24s %7d  %s → %s\n", s.Name, s.Items, s.From, s.To)
		} else {
			fmt.Fprintf(out, "  skip %-24s nothing found\n", s.Name)
		}
	})
	if err == nil {
		fmt.Fprintf(out, "\n%d prompts, %d tokens, %d models, %d commits, %d repos started, %d active days, longest streak %d days (%.1fs)\n",
			st.Prompts, st.Tokens, st.Models, st.Commits, st.ReposStarted, st.ActiveDays, st.LongestStreak, time.Since(start).Seconds())
		if m := machines(st); m != "" {
			fmt.Fprintln(out, strings.TrimPrefix(m, ", "))
		}
	}
	return st, path, err
}

// machines says what was added when the year spans several computers.
func machines(st *scan.Stats) string {
	if st == nil || len(st.Machines) < 2 {
		return ""
	}
	var names []string
	for _, m := range st.Machines {
		names = append(names, m.Label)
	}
	return fmt.Sprintf(", added up across %d machines (%s); %d shared commits counted once", len(names), strings.Join(names, ", "), st.SharedCommits)
}

// Done prints where the story went.
func Done(out io.Writer, path string, opened bool, plain bool) {
	if plain {
		fmt.Fprintf(out, "Story: %s\nTokens used to draw it: 0 (no model was called)\n", path)
		return
	}
	verb := "Open it in your browser"
	if opened {
		verb = "Opened in your browser"
	}
	lipgloss.Fprintf(out, "\n  %s  %s\n  %s\n  %s\n\n", sOK, sPath.Render(path),
		sBig.Render("0 tokens")+sDim.Render(" used to draw it. No model was called."),
		sDim.Render(verb+". Nothing was uploaded."))
	lipgloss.Fprintf(out, "  %s\n", sDim.Render("Want it explained? Add the skill, then ask your coding agent: npx skills add thecloudranger/builderwrapped"))
	lipgloss.Fprintf(out, "  %s\n\n", sDim.Render("If it got your year right, a star helps others find it: github.com/thecloudranger/builderwrapped"))
}

func comma(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func shortDate(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("Jan 2")
}
