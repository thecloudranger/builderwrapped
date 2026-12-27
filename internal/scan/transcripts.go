package scan

import (
	"bytes"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/diag"
)

// transcriptFacts is what one pass over Claude Code's transcripts yields.
type transcriptFacts struct {
	tokens map[string]int64 // model -> tokens, for replies after the stats cache ends
	limits []time.Time      // usage limit notices and errors
	wreck  Wreckage
	labour labourBook
}

var (
	reMsgID = regexp.MustCompile(`"id":"(msg_[^"]+)"`)
	reModel = regexp.MustCompile(`"model":"([^"<]+)"`)
	reUsage = []*regexp.Regexp{
		regexp.MustCompile(`"usage":\{"input_tokens":(\d+)`),
		regexp.MustCompile(`"usage":\{[^}]*?"cache_creation_input_tokens":(\d+)`),
		regexp.MustCompile(`"usage":\{[^}]*?"output_tokens":(\d+)`),
	}
	reText   = regexp.MustCompile(`"type":"text","text":"((?:[^"\\]|\\.)*)"`)
	reTool   = regexp.MustCompile(`"type":"tool_use","id":"[^"]+","name":"([^"]+)"`)
	reBash   = regexp.MustCompile(`"name":"Bash","input":\{"command":"((?:[^"\\]|\\.)*)"`)
	hitLimit = [][]byte{[]byte(`"error":"rate_limit"`), []byte("sage limit reached")}

	hasText  = []byte(`"type":"text"`)
	hasTool  = []byte(`"type":"tool_use"`)
	hasBash  = []byte(`"name":"Bash"`)
	isReply  = []byte(`"type":"assistant"`)
	isNotice = []byte(`"type":"system"`)
	agreed   = [][]byte{[]byte("ou're absolutely right"), []byte("ou’re absolutely right"), []byte("ou are absolutely right")}
)

// readTranscripts reads every Claude Code transcript once. Lines can hold whole files,
// so it matches the few fields it needs instead of decoding JSON, and looks only at
// replies and system notices. Text is matched, counted and dropped: nothing is kept.
//
// A reply split over several lines (thinking, text, tool calls) repeats its message id
// and token usage on each line, so tokens are counted once per id while phrases and
// commands are counted on every distinct line. Usage limit notices are returned as
// times; Run folds repeats of the same limit together.
func readTranscripts(o Options, cacheEnd string) transcriptFacts {
	f := transcriptFacts{tokens: map[string]int64{}, labour: newLabourBook()}
	year := strconv.Itoa(o.Year)
	replies := map[string]bool{}
	seenLine := map[uint64]bool{} // resumed sessions copy earlier lines into a new file
	files, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*.jsonl"))
	nested, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*", "*.jsonl"))
	t0, bytesRead := time.Now(), int64(0)
	defer func() {
		diag.Printf("claude transcripts: %d files (%.1f MB) in %s", len(files)+len(nested), float64(bytesRead)/(1<<20), time.Since(t0).Round(time.Millisecond))
	}()
	for _, path := range append(files, nested...) {
		if fi, err := os.Stat(path); err == nil {
			bytesRead += fi.Size()
		}
		var sess session // each transcript file is one session
		forEachLine(path, func(line []byte) {
			if skipLine(line) {
				// Still note when it happened: these rows mark when you were at work.
				if ts := lastField(line[max(0, len(line)-2048):], `"timestamp":"`); len(ts) >= 10 && ts[:4] == year {
					if t, ok := parseTS(ts); ok {
						sess.at(t)
					}
				}
				return
			}
			ts := field(line, `"timestamp":"`, `"`)
			if len(ts) < 10 || ts[:4] != year {
				return
			}
			if t, ok := parseTS(ts); ok {
				sess.at(t)
			}
			switch {
			case bytes.Contains(line, isReply):
				h := fnv.New64a()
				h.Write(line)
				if seenLine[h.Sum64()] {
					return
				}
				seenLine[h.Sum64()] = true
				// Count the phrase anywhere in the reply, and note how much of it was in
				// commands, files and thinking rather than said to you.
				// The regexes are slow on long lines, so each runs only when a plain byte
				// search says the line can match.
				total := 0
				for _, phrase := range agreed {
					total += bytes.Count(line, phrase)
				}
				if total > 0 {
					said := 0
					if bytes.Contains(line, hasText) {
						for _, m := range reText.FindAllSubmatch(line, -1) {
							for _, phrase := range agreed {
								said += bytes.Count(m[1], phrase)
							}
						}
					}
					f.wreck.AbsolutelyRight += total
					f.wreck.RightInWork += total - said
				}
				var cmds [][][]byte
				if bytes.Contains(line, hasBash) {
					cmds = reBash.FindAllSubmatch(line, -1)
				}
				for _, m := range cmds {
					if risky(m[1]) {
						f.wreck.RiskyCommands++
					}
				}
				var tools [][][]byte
				if bytes.Contains(line, hasTool) {
					tools = reTool.FindAllSubmatch(line, -1)
				}
				for i, m := range tools {
					cmd := ""
					if string(m[1]) == "Bash" && i < len(cmds) {
						cmd = string(cmds[min(i, len(cmds)-1)][1])
					}
					if mode := toolMode(string(m[1]), cmd); mode >= 0 {
						sess.tools[mode]++
					}
				}
				id := match(reMsgID, line)
				if id == "" || replies[id] {
					return
				}
				replies[id] = true
				if ts[:10] > cacheEnd {
					var n int64
					for _, re := range reUsage {
						v, _ := strconv.ParseInt(match(re, line), 10, 64)
						n += v
					}
					f.tokens[match(reModel, line)] += n
				}
			}
			if bytes.Contains(line, hitLimit[0]) || (bytes.Contains(line, isNotice) && bytes.Contains(line, hitLimit[1])) {
				if t, ok := parseTS(ts); ok {
					f.limits = append(f.limits, t)
				}
			}
		})
		f.labour.add(&sess)
	}
	delete(f.tokens, "")
	delete(f.tokens, "<synthetic>")
	return f
}

// skipLine reports lines that can't hold a reply, a notice or a usage limit: your own
// turns, tool output and Claude Code's bookkeeping rows. Most of a transcript's bytes
// are in these, and their type is in the first few hundred bytes, so the rest of the
// line is never searched.
func skipLine(line []byte) bool {
	head := line[:min(len(line), 512)]
	switch field(head, `"type":"`, `"`) {
	case "", "assistant", "system", "message":
		return false
	}
	return true
}

// lastField returns the value after the last key in b. A row's own timestamp comes after
// its message, so the end of the line holds it.
func lastField(b []byte, key string) string {
	i := bytes.LastIndex(b, []byte(key))
	if i < 0 {
		return ""
	}
	v := b[i+len(key):]
	if j := bytes.IndexByte(v, '"'); j > 0 {
		return string(v[:j])
	}
	return ""
}

// field returns the first non-empty value after key, up to the next byte in stop: the
// same result as the regexp key([^stop]+)", found with plain byte searches.
func field(line []byte, key, stop string) string {
	k := []byte(key)
	for {
		i := bytes.Index(line, k)
		if i < 0 {
			return ""
		}
		line = line[i+len(k):]
		j := bytes.IndexAny(line, stop)
		if j > 0 && line[j] == '"' {
			return string(line[:j])
		}
	}
}

func match(re *regexp.Regexp, b []byte) string {
	if m := re.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}
