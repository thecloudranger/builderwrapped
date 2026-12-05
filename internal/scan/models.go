package scan

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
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

// usage is what a harness reader finds: when each prompt was typed, and tokens per model.
type usage struct {
	prompts []time.Time
	tokens  map[string]int64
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

func newUsage() usage { return usage{tokens: map[string]int64{}} }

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
	prompts, src := claudePrompts(o)
	u.prompts = prompts
	var cache struct {
		DailyModelTokens []struct {
			Date          string           `json:"date"`
			TokensByModel map[string]int64 `json:"tokensByModel"`
		} `json:"dailyModelTokens"`
	}
	data, err := os.ReadFile(filepath.Join(o.Home, ".claude", "stats-cache.json"))
	if err != nil || json.Unmarshal(data, &cache) != nil {
		return u, src
	}
	cacheEnd := ""
	for _, d := range cache.DailyModelTokens {
		if t, err := time.ParseInLocation("2006-01-02", d.Date, o.Loc); err == nil && t.Year() == o.Year {
			for m, n := range d.TokensByModel {
				u.tokens[m] += n
			}
		}
		cacheEnd = max(cacheEnd, d.Date)
	}
	// The cache can stop updating; transcripts cover the days after it.
	for m, n := range claudeTranscriptTokens(o, cacheEnd) {
		u.tokens[m] += n
	}
	return u, src
}

var (
	reMsgID = regexp.MustCompile(`"id":"(msg_[^"]+)"`)
	reModel = regexp.MustCompile(`"model":"([^"<]+)"`)
	reTS    = regexp.MustCompile(`"timestamp":"([^"]+)"`)
	reUsage = map[string]*regexp.Regexp{
		"input":  regexp.MustCompile(`"usage":\{"input_tokens":(\d+)`),
		"create": regexp.MustCompile(`"usage":\{[^}]*?"cache_creation_input_tokens":(\d+)`),
		"output": regexp.MustCompile(`"usage":\{[^}]*?"output_tokens":(\d+)`),
	}
)

// claudeTranscriptTokens adds up assistant replies in Claude Code transcripts dated
// after `after` (YYYY-MM-DD). Lines can hold whole files, so it matches the few
// fields it needs instead of decoding JSON, and skips every line that is not a reply.
// A reply split over several lines repeats its message id; it is counted once.
func claudeTranscriptTokens(o Options, after string) map[string]int64 {
	out := map[string]int64{}
	seen := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*.jsonl"))
	nested, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*", "*.jsonl"))
	marker := []byte(`"type":"assistant"`)
	for _, f := range append(files, nested...) {
		if fi, err := os.Stat(f); err != nil || fi.ModTime().Format("2006-01-02") <= after {
			continue // last written before the cache ended: the cache has it
		}
		forEachLine(f, func(line []byte) {
			if !bytes.Contains(line, marker) {
				return
			}
			id, ts := match(reMsgID, line), match(reTS, line)
			if id == "" || seen[id] || len(ts) < 10 || ts[:10] <= after || ts[:4] != strconv.Itoa(o.Year) {
				return
			}
			seen[id] = true
			var n int64
			for _, re := range reUsage {
				v, _ := strconv.ParseInt(match(re, line), 10, 64)
				n += v
			}
			out[match(reModel, line)] += n
		})
	}
	delete(out, "")
	delete(out, "<synthetic>")
	return out
}

func match(re *regexp.Regexp, b []byte) string {
	if m := re.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// codexUsage reads Codex session logs. Each turn_context names the model for the
// turns that follow; each token_count event carries that turn's usage.
func codexUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "Codex sessions"}
	files, _ := filepath.Glob(filepath.Join(o.Home, ".codex", "sessions", strconv.Itoa(o.Year), "*", "*", "*.jsonl"))
	for _, f := range files {
		model := ""
		ok := forEachLine(f, func(line []byte) {
			var e struct {
				Timestamp string `json:"timestamp"`
				Type      string `json:"type"`
				Payload   struct {
					Type  string `json:"type"`
					Model string `json:"model"`
					Info  *struct {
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
			switch {
			case e.Type == "turn_context":
				model = e.Payload.Model
				if t, ok := parseTS(e.Timestamp); ok {
					u.prompts = append(u.prompts, t)
				}
			case e.Payload.Type == "token_count" && e.Payload.Info != nil && model != "":
				l := e.Payload.Info.Last
				u.tokens[model] += l.Input - l.Cached + l.Output
			}
		})
		if ok {
			src.Items++
		}
	}
	src.Found = src.Items > 0
	span(&src, u.prompts, o.Loc)
	return u, src
}

// opencodeUsage asks OpenCode's SQLite database for prompt times and tokens per model,
// through the sqlite3 command so builderwrapped needs no database driver.
func opencodeUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "OpenCode database"}
	db := filepath.Join(o.Home, ".local", "share", "opencode", "opencode.db")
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
