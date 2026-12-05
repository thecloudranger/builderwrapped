package render

import (
	"embed"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/thecloudranger/builderwrapped/internal/scan"
)

// Vibes draws sheet 1: prompts across harnesses, how they split, and the model each
// harness leaned on most.
func Vibes(st *scan.Stats, o Opts) string {
	s := newSheet("vibes", risoPaper, o)
	hs := byPrompts(st.Harnesses)
	caption := "prompts typed this year"
	switch len(hs) {
	case 1:
		caption = "prompts typed into " + hs[0].Name
	case 2, 3, 4, 5, 6:
		caption = fmt.Sprintf("prompts across %d coding harnesses", len(hs))
	}
	top := s.hero("The vibes", commaInt(st.Prompts), caption, yellow)

	if len(hs) > 0 {
		s.harnessMix(hs, top)
	}
	s.facts(
		fact{fmt.Sprint(st.Models), "models used"},
		fact{short(st.Tokens), "tokens in and out"},
		fact{fmt.Sprintf("%d days", st.LongestStreak), "longest streak"},
		fact{fmt.Sprint(st.ActiveDays), "active days"},
	)
	return s.close(st, o, 1, "prompt log, token logs and shell history")
}

// harnessMix draws the split bar, then one callout per harness with its top model,
// joined to its segment by a leader line, like the notes on a drawing.
func (s *sheet) harnessMix(hs []scan.HarnessUse, top int) {
	const barH, stampR = 56, 34
	x0, width := margin, W-2*margin
	total := 0
	for _, h := range hs {
		total += h.Prompts
	}
	cols := min(len(hs), 4)
	gap := 24
	colW := (width - gap*(cols-1)) / cols
	stampY := top + barH + 96

	x := float64(x0)
	for i, h := range hs[:cols] {
		w := float64(width) * float64(h.Prompts) / float64(max(total, 1))
		ink := harnessInk[i%len(harnessInk)]
		s.f(`<rect class="grow" style="--i:%d" x="%.1f" y="%d" width="%.1f" height="%d" fill="%s"><title>%s: %s prompts</title></rect>`,
			i, x, top, w, barH, ink.bg, h.Name, commaInt(h.Prompts))
		if w > 170 {
			s.text(int(x)+14, top+barH/2+9, 25, "body", 600, h.Name, `fill="`+ink.fg+`"`)
		}

		// Leader: down from the segment, across, down to the stamp.
		cx := x0 + i*(colW+gap) + stampR
		sx := int(x + w/2)
		elbow := top + barH + 22 + i*12
		s.f(`<path d="M%d %dV%dH%dV%d" fill="none" stroke="%s" stroke-width="2"/>`, sx, top+barH, elbow, cx, stampY-stampR, s.ink)
		s.f(`<circle cx="%d" cy="%d" r="4"/>`, sx, top+barH)

		// Callout: stamp with the harness mark, then the model name and the harness.
		s.f(`<circle cx="%d" cy="%d" r="%d" fill="%s" stroke="%s" stroke-width="3"/>`, cx, stampY, stampR, ink.bg, s.ink)
		s.icon(h.Name, cx, stampY, stampR, ink.fg)
		name := "no model logs"
		if m, ok := h.Top(); ok {
			name = ModelName(m.Model)
		}
		tx := x0 + i*(colW+gap)
		nameY := stampY + stampR + 46
		s.text(tx, nameY, fitSize(name, colW, 40), "display", 700, name)
		s.banner(tx, nameY+16, h.Name, ink.bg, ink.fg)
		x += w
	}
	s.rect(x0, top, width, barH, "none", 3)
}

// banner is a filled tag naming a harness, in the same colors as its bar segment.
func (s *sheet) banner(x, y int, label, bg, fg string) {
	const size, padX, h = 21, 12, 34
	w := len(label)*size*31/50 + 2*padX // Instrument Sans semibold: ~0.62em a character
	s.f(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s" stroke="%s" stroke-width="2"/>`, x, y, w, h, bg, s.ink)
	s.text(x+padX, y+h/2+7, size, "body", 600, label, `fill="`+fg+`"`)
}

// harnessInk colors the bar segments and stamps in order: navy, yellow, chalk.
var harnessInk = []struct{ bg, fg string }{{navy, pink}, {yellow, navy}, {chalk, navy}, {pink, navy}}

func byPrompts(hs []scan.HarnessUse) []scan.HarnessUse {
	out := append([]scan.HarnessUse(nil), hs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Prompts > out[j].Prompts })
	return out
}

// fitSize is the largest display size, up to largest, at which s fits in width.
// Big Shoulders runs about half an em per character.
func fitSize(s string, width, largest int) int {
	return min(largest, width*9/4/max(len(s), 1))
}

//go:embed icons/*.svg
var iconFS embed.FS

// harnessIcon names the mark drawn for each harness (Simple Icons, CC0; see icons/NOTICE.md).
var harnessIcon = map[string]string{"Claude Code": "claude", "Codex": "openai", "OpenCode": "opencode"}

var rePathD = regexp.MustCompile(`<path d="([^"]+)"`)

// icon draws the harness mark centered in a stamp, or its initial if there is no mark.
func (s *sheet) icon(harness string, cx, cy, r int, fill string) {
	data, err := iconFS.ReadFile("icons/" + harnessIcon[harness] + ".svg")
	m := rePathD.FindSubmatch(data)
	if err != nil || m == nil {
		s.text(cx, cy+r/3, r, "display", 900, harness[:1], `text-anchor="middle"`, `fill="`+fill+`"`)
		return
	}
	size := float64(r) * 1.1 // icons are drawn on a 24-unit grid
	s.f(`<path transform="translate(%.1f %.1f) scale(%.3f)" d="%s" fill="%s"/>`,
		float64(cx)-size/2, float64(cy)-size/2, size/24, m[1], fill)
}

// ModelName turns a model id into the name people use: claude-opus-5-5 is "Opus 5.5",
// gpt-5.6-sol is "GPT-5.6 Sol", deepseek-v4.1-flash is "DeepSeek V4.1 Flash".
func ModelName(id string) string {
	var words []string
	numeric := func(s string) bool { return s != "" && strings.Trim(s, "0123456789.") == "" }
	for _, p := range strings.Split(strings.TrimPrefix(id, "claude-"), "-") {
		n := len(words)
		switch {
		case numeric(p) && n > 0 && numeric(words[n-1]):
			words[n-1] += "." + p // opus-5-5 → 5.5
		case numeric(p) && n > 0 && words[n-1] == "GPT":
			words[n-1] += "-" + p // gpt-5.6 → GPT-5.6
		case modelWords[p] != "":
			words = append(words, modelWords[p])
		default:
			r := []rune(p)
			r[0] = unicode.ToUpper(r[0])
			words = append(words, string(r))
		}
	}
	return strings.Join(words, " ")
}

var modelWords = map[string]string{"gpt": "GPT", "deepseek": "DeepSeek", "qwen": "Qwen", "glm": "GLM", "kimi": "Kimi"}
