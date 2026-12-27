//go:build js && wasm

// Command wasm is builderwrapped for the browser. The page picks the folders, gives them
// to this program as a read-only file system, and gets the story back. It reads the
// same files the CLI does, with the same code, minus git, which a browser can't run.
//
// Arguments: home, IANA time zone, year, handle. Progress goes to globalThis.bwProgress
// and the result, as JSON, to globalThis.bwResult.
package main

import (
	"encoding/json"
	"os"
	"strconv"
	"syscall/js"
	"time"
	_ "time/tzdata" // the browser has no zoneinfo files to load time zones from

	"github.com/thecloudranger/builderwrapped/internal/render"
	"github.com/thecloudranger/builderwrapped/internal/scan"
)

type result struct {
	Year    int                `json:"year"`
	Prompts int                `json:"prompts"`
	Tokens  int64              `json:"tokens"`
	Days    int                `json:"active_days"`
	Seconds float64            `json:"seconds"`
	Sources []scan.Source      `json:"sources"`
	Months  []int              `json:"months"` // prompts per month, January first
	Sheets  []render.DeckSheet `json:"sheets"`
	Skipped []string           `json:"skipped"`
	Fonts   string             `json:"fonts"`
	Story   string             `json:"story"`
	Post    string             `json:"post"`
	Error   string             `json:"error,omitempty"`
}

func main() {
	arg := func(i int, def string) string {
		if len(os.Args) > i && os.Args[i] != "" {
			return os.Args[i]
		}
		return def
	}
	loc, err := time.LoadLocation(arg(2, "UTC"))
	if err != nil {
		loc = time.UTC
	}
	year, err := strconv.Atoi(arg(3, ""))
	if err != nil {
		year = time.Now().In(loc).Year()
	}
	progress := js.Global().Get("bwProgress")
	report := func(args ...any) {
		if progress.Type() == js.TypeFunction {
			progress.Invoke(args...)
		}
	}
	st, err := scan.Run(scan.Options{
		Home: arg(1, "/home"), Year: year, Loc: loc, Machine: "browser", NoGit: true,
		OnStart: func(name string) { report("start", name) },
		OnDone:  func(s scan.Source) { report("done", s.Name, s.Found, s.Items) },
	})
	r := result{Year: year}
	if err != nil {
		r.Error = err.Error()
	} else {
		o := render.Opts{Handle: arg(4, "")}
		r = result{Year: st.Year, Prompts: st.Prompts, Tokens: st.Tokens, Days: st.ActiveDays,
			Seconds: st.ReadSeconds, Sources: st.Sources, Sheets: render.Deck(st, o),
			Months: months(st), Skipped: render.Skipped(st), Fonts: render.FontFaceCSS(o.Lang),
			Story: render.Story(st, o), Post: render.SummaryText(st)}
	}
	b, _ := json.Marshal(r)
	js.Global().Call("bwResult", string(b))
}

// months is the year's prompts per month, for the drawing the page plots while it waits.
func months(st *scan.Stats) []int {
	out := make([]int, 12)
	for _, m := range st.Months {
		if t, err := time.Parse("2006-01", m.Month); err == nil && t.Year() == st.Year {
			out[t.Month()-1] += m.Prompts
		}
	}
	return out
}
