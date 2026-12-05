package scan

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/diag"
)

// Tokens are fresh input plus output: what a model read new and wrote. Cache reads
// are left out, so one long session does not count the same context a hundred times.

// ModelUse is one model as used through one harness during the year.
type ModelUse struct {
	Harness string `json:"harness"`
	Model   string `json:"model"`
	Tokens  int64  `json:"tokens"`
}

// HarnessUse is one coding harness's year: prompts typed, tokens, models.
type HarnessUse struct {
	Name    string     `json:"name"`
	Prompts int        `json:"prompts"`
	Tokens  int64      `json:"tokens"`
	Models  []ModelUse `json:"models"` // most tokens first
}

// Top returns the harness's most used model, or false if it has none.
func (h HarnessUse) Top() (ModelUse, bool) {
	if len(h.Models) == 0 {
		return ModelUse{}, false
	}
	return h.Models[0], true
}

// usage is what a harness reader finds: when each prompt was typed, tokens per model,
// and anything that went wrong along the way.
type usage struct {
	prompts []time.Time
	tokens  map[string]int64
	limits  []time.Time // moments the harness stopped at its usage limit
	wreck   Wreckage
	labour  labourBook
}

// harnessReaders are the coding harnesses builderwrapped understands. Adding one
// means writing a reader that returns prompt times and tokens per model.
var harnessReaders = []struct {
	name string
	read func(Options) (usage, Source)
}{
	{"Claude Code", claudeUsage},
	{"Codex", codexUsage},
	{"OpenCode", opencodeUsage},
}

func newUsage() usage { return usage{tokens: map[string]int64{}, labour: newLabourBook()} }

func (u usage) harness(name string) HarnessUse {
	h := HarnessUse{Name: name, Prompts: len(u.prompts)}
	for m, t := range u.tokens {
		if t > 0 {
			h.Models = append(h.Models, ModelUse{name, m, t})
			h.Tokens += t
		}
	}
	sort.Slice(h.Models, func(i, j int) bool {
		if h.Models[i].Tokens != h.Models[j].Tokens {
			return h.Models[i].Tokens > h.Models[j].Tokens
		}
		return h.Models[i].Model < h.Models[j].Model
	})
	return h
}

// claudeUsage takes prompts from Claude Code's prompt log and tokens per model from
// its stats cache, which keeps daily totals after the transcripts are deleted.
func claudeUsage(o Options) (usage, Source) {
	u := newUsage()
	prompts, limits, vented, src := claudePrompts(o)
	u.prompts, u.limits = prompts, limits
	var cache struct {
		DailyModelTokens []struct {
			Date          string           `json:"date"`
			TokensByModel map[string]int64 `json:"tokensByModel"`
		} `json:"dailyModelTokens"`
	}
	cacheEnd := ""
	cachePath := filepath.Join(o.Home, ".claude", "stats-cache.json")
	diag.Printf("claude stats cache: %s", diag.File(cachePath))
	if data, err := os.ReadFile(cachePath); err == nil {
		if err := json.Unmarshal(data, &cache); err != nil { // a broken cache just means no cached days
			diag.Printf("claude stats cache: unreadable: %v", err)
		}
	}
	for _, d := range cache.DailyModelTokens {
		if t, err := time.ParseInLocation("2006-01-02", d.Date, o.Loc); err == nil && t.Year() == o.Year {
			for m, n := range d.TokensByModel {
				u.tokens[m] += n
			}
		}
		cacheEnd = max(cacheEnd, d.Date)
	}
	// The cache can stop updating; transcripts cover the days after it.
	diag.Printf("claude stats cache: %d days, last %q", len(cache.DailyModelTokens), cacheEnd)
	t := readTranscripts(o, cacheEnd)
	for m, n := range t.tokens {
		u.tokens[m] += n
	}
	u.wreck = t.wreck
	u.wreck.Vented = vented
	u.labour = t.labour
	u.limits = append(u.limits, t.limits...)
	return u, src
}

// codexUsage reads Codex session logs. Each turn_context names the model for the
// turns that follow; each token_count event carries that turn's usage.
func codexUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "Codex sessions"}
	files, _ := filepath.Glob(filepath.Join(o.Home, ".codex", "sessions", strconv.Itoa(o.Year), "*", "*", "*.jsonl"))
	diag.Printf("codex: %s, %d session files in %d", diag.File(filepath.Join(o.Home, ".codex")), len(files), o.Year)
	for _, f := range files {
		model := ""
		var sess session
		ok := forEachLine(f, func(line []byte) {
			var e struct {
				Timestamp string `json:"timestamp"`
				Type      string `json:"type"`
				Payload   struct {
					Type      string `json:"type"`
					Model     string `json:"model"`
					Name      string `json:"name"`
					Input     string `json:"input"`     // custom tools: the code or patch run
					Arguments string `json:"arguments"` // function tools: JSON arguments
					Limits    *struct {
						Primary, Secondary *struct {
							Used    float64 `json:"used_percent"`
							ResetAt int64   `json:"resets_at"`
						}
					} `json:"rate_limits"`
					Info *struct {
						Last struct {
							Input  int64 `json:"input_tokens"`
							Cached int64 `json:"cached_input_tokens"`
							Output int64 `json:"output_tokens"`
						} `json:"last_token_usage"`
					} `json:"info"`
				} `json:"payload"`
			}
			if json.Unmarshal(line, &e) != nil {
				return
			}
			if t, ok := parseTS(e.Timestamp); ok {
				sess.at(t)
			}
			switch e.Payload.Type {
			case "custom_tool_call", "function_call", "local_shell_call":
				if m := toolMode(e.Payload.Name, e.Payload.Input+e.Payload.Arguments); m >= 0 {
					sess.tools[m]++
				}
			case "web_search_call":
				sess.tools[modeResearch]++
			}
			switch {
			case e.Type == "turn_context":
				model = e.Payload.Model
				if t, ok := parseTS(e.Timestamp); ok {
					u.prompts = append(u.prompts, t)
				}
			case e.Payload.Type == "token_count":
				if e.Payload.Info != nil && model != "" {
					l := e.Payload.Info.Last
					u.tokens[model] += l.Input - l.Cached + l.Output
				}
				if r := e.Payload.Limits; r != nil {
					for _, w := range []*struct {
						Used    float64 `json:"used_percent"`
						ResetAt int64   `json:"resets_at"`
					}{r.Primary, r.Secondary} {
						if w != nil && w.Used >= 100 {
							u.limits = append(u.limits, time.Unix(w.ResetAt, 0)) // one per window
						}
					}
				}
			}
		})
		if ok {
			src.Items++
			u.labour.add(&sess)
		}
	}
	src.Found = src.Items > 0
	span(&src, u.prompts, o.Loc)
	u.wreck.Vented = codexVented(o)
	return u, src
}

// codexVented counts the prompts in Codex's prompt log that vent. Text is matched and dropped.
func codexVented(o Options) (n int) {
	forEachLine(filepath.Join(o.Home, ".codex", "history.jsonl"), func(line []byte) {
		var row struct {
			TS   int64  `json:"ts"`
			Text string `json:"text"`
		}
		if json.Unmarshal(line, &row) == nil && inYear(time.Unix(row.TS, 0), o) && venting.MatchString(row.Text) {
			n++
		}
	})
	return n
}

// opencodeUsage asks OpenCode's SQLite database for prompt times and tokens per model,
// through the sqlite3 command so builderwrapped needs no database driver.
func opencodeUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "OpenCode database"}
	db := filepath.Join(o.Home, ".local", "share", "opencode", "opencode.db")
	diag.Printf("opencode: %s", diag.File(db))
	if _, err := os.Stat(db); err != nil {
		return u, src
	}
	from := time.Date(o.Year, 1, 1, 0, 0, 0, 0, o.Loc).UnixMilli()
	to := time.Date(o.Year+1, 1, 1, 0, 0, 0, 0, o.Loc).UnixMilli()
	inYear := fmt.Sprintf("time_created >= %d and time_created < %d", from, to)
	role := "json_extract(data,'$.role')"

	var prompts []struct{ T int64 }
	var models []struct {
		Model  string
		Tokens int64
	}
	err := sqliteJSON(db, &prompts, "select time_created as t from message where "+role+"='user' and "+inYear)
	if err == nil {
		err = sqliteJSON(db, &models, `select json_extract(data,'$.modelID') as model,
			sum(coalesce(json_extract(data,'$.tokens.input'),0) + coalesce(json_extract(data,'$.tokens.output'),0)) as tokens
			from message where `+role+`='assistant' and `+inYear+` group by 1`)
	}
	if err != nil {
		diag.Printf("opencode: sqlite3 query failed: %v", err)
		src.Name += " (needs sqlite3)"
		return u, src
	}
	for _, p := range prompts {
		u.prompts = append(u.prompts, time.UnixMilli(p.T))
	}
	for _, m := range models {
		u.tokens[m.Model] += m.Tokens
	}
	src.Found, src.Items = len(u.prompts) > 0, len(u.prompts)
	span(&src, u.prompts, o.Loc)
	return u, src
}

// sqliteJSON runs a read-only query through the sqlite3 command and decodes its rows.
func sqliteJSON(db string, rows any, query string) error {
	out, err := exec.Command("sqlite3", "-readonly", "-json", db, query).Output()
	if err != nil || len(out) == 0 {
		return err
	}
	return json.Unmarshal(out, rows)
}

// forEachLine calls fn for every line of a file, however long. It reports whether
// the file could be opened.
func forEachLine(path string, fn func([]byte)) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			fn(line)
		}
		if err != nil {
			return true
		}
	}
}
