package scan

import (
	"bufio"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/diag"
	"github.com/thecloudranger/builderwrapped/internal/sqlite"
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
	{"Cursor", cursorUsage},
	{"Antigravity", antigravityUsage},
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

// opencodeUsage reads prompt times and tokens per model from OpenCode's database. Older
// versions keep messages in `message`; newer ones in `session_message`, which also holds
// copies of the old rows, so both are read and each message id counts once.
func opencodeUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "OpenCode database"}
	path := filepath.Join(o.Home, ".local", "share", "opencode", "opencode.db")
	diag.Printf("opencode: %s", diag.File(path))
	db, ok := openDB(path, "opencode")
	if !ok {
		return u, src
	}
	defer db.Close()
	seen := map[string]bool{}
	add := func(id string, at int64, prompt bool, model string, tokens int64) {
		t := time.UnixMilli(at)
		if seen[id] || !inYear(t, o) {
			return
		}
		seen[id] = true
		if prompt {
			u.prompts = append(u.prompts, t)
		} else if model != "" {
			u.tokens[model] += tokens
		}
	}
	var row opencodeMessage
	read := func(table string, kind func(sqlite.Row) string) {
		if !db.HasTable(table) {
			return
		}
		err := db.Rows(table, func(r sqlite.Row) bool {
			id, _ := r["id"].(string)
			at, _ := r["time_created"].(int64)
			data, _ := r["data"].(string)
			row = opencodeMessage{}
			if json.Unmarshal([]byte(data), &row) != nil {
				return true
			}
			switch k := kind(r); k {
			case "user":
				add(id, at, true, "", 0)
			case "assistant":
				add(id, at, false, cmp.Or(row.Model.ID, row.ModelID), row.Tokens.Input+row.Tokens.Output)
			}
			return true
		})
		if err != nil {
			diag.Printf("opencode: %s: %v", table, err)
		}
	}
	read("session_message", func(r sqlite.Row) string { s, _ := r["type"].(string); return s })
	read("message", func(sqlite.Row) string { return row.Role })
	src.Found, src.Items = len(u.prompts) > 0, len(u.prompts)
	span(&src, u.prompts, o.Loc)
	return u, src
}

// opencodeMessage is the part of an OpenCode message row's data that is read. Old rows
// name the model in modelID and the speaker in role; new rows use model.id and a type column.
type opencodeMessage struct {
	Role    string `json:"role"`
	ModelID string `json:"modelID"`
	Model   struct {
		ID string `json:"id"`
	} `json:"model"`
	Tokens struct {
		Input  int64 `json:"input"`
		Output int64 `json:"output"`
	} `json:"tokens"`
}

// cursorUsage reads Cursor's chats from its state database. Each chat message is a
// "bubbleId:" row: type 1 is a prompt you typed, type 2 a reply with its model and token
// count. Cursor often stores 0 tokens, so its prompts count but its tokens may not.
func cursorUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "Cursor chats"}
	path := filepath.Join(o.Home, "Library", "Application Support", "Cursor", "User", "globalStorage", "state.vscdb")
	if runtime.GOOS == "linux" {
		path = filepath.Join(o.Home, ".config", "Cursor", "User", "globalStorage", "state.vscdb")
	} else if appData := os.Getenv("APPDATA"); runtime.GOOS == "windows" && appData != "" {
		path = filepath.Join(appData, "Cursor", "User", "globalStorage", "state.vscdb")
	}
	diag.Printf("cursor: %s", diag.File(path))
	db, ok := openDB(path, "cursor")
	if !ok {
		return u, src
	}
	defer db.Close()
	undated := 0
	err := db.Rows("cursorDiskKV", func(r sqlite.Row) bool {
		key := text(r["key"])
		if !strings.HasPrefix(key, "bubbleId:") {
			return true
		}
		var b struct {
			Type      int    `json:"type"`
			CreatedAt string `json:"createdAt"`
			ModelInfo struct {
				ModelName string `json:"modelName"`
			} `json:"modelInfo"`
			TokenCount struct {
				InputTokens  int64 `json:"inputTokens"`
				OutputTokens int64 `json:"outputTokens"`
			} `json:"tokenCount"`
		}
		if json.Unmarshal([]byte(text(r["value"])), &b) != nil {
			return true
		}
		t, err := time.Parse(time.RFC3339, b.CreatedAt)
		if err != nil {
			undated++
			return true
		}
		if !inYear(t, o) {
			return true
		}
		switch b.Type {
		case 1:
			u.prompts = append(u.prompts, t)
		case 2:
			model := b.ModelInfo.ModelName
			if model == "" || model == "default" {
				model = "auto" // Cursor's Auto mode, which picks the model itself
			}
			u.tokens[model] += b.TokenCount.InputTokens + b.TokenCount.OutputTokens
		}
		return true
	})
	if err != nil {
		diag.Printf("cursor: %v", err)
	}
	diag.Printf("cursor: %d prompts in %d, %d messages without a date", len(u.prompts), o.Year, undated)
	src.Found, src.Items = len(u.prompts) > 0, len(u.prompts)
	span(&src, u.prompts, o.Loc)
	return u, src
}

// openDB opens a harness's SQLite database, logging why when it can't.
func openDB(path, name string) (*sqlite.DB, bool) {
	db, err := sqlite.Open(path)
	if err != nil {
		if !os.IsNotExist(err) {
			diag.Printf("%s: can't read the database: %v", name, err)
		}
		return nil, false
	}
	return db, true
}

// text reads a SQLite value that may be stored as text or as a blob.
func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	}
	return ""
}

// forEachLine calls fn for every line of a file, however long. The slice is only valid
// during the call: fn must copy anything it keeps. It reports whether the file could
// be opened.
func forEachLine(path string, fn func([]byte)) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var long []byte // a line longer than the buffer, put back together
	for {
		chunk, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			long = append(long, chunk...)
			continue
		}
		line := chunk
		if len(long) > 0 {
			long = append(long, chunk...)
			line = long
		}
		if len(line) > 0 {
			fn(line)
		}
		long = long[:0]
		if err != nil {
			return true
		}
	}
}
