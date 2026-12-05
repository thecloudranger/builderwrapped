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
	reTS    = regexp.MustCompile(`"timestamp":"([^"]+)"`)
	reUsage = []*regexp.Regexp{
		regexp.MustCompile(`"usage":\{"input_tokens":(\d+)`),
		regexp.MustCompile(`"usage":\{[^}]*?"cache_creation_input_tokens":(\d+)`),
		regexp.MustCompile(`"usage":\{[^}]*?"output_tokens":(\d+)`),
	}
	reText   = regexp.MustCompile(`"type":"text","text":"((?:[^"\\]|\\.)*)"`)
	reTool   = regexp.MustCompile(`"type":"tool_use","id":"[^"]+","name":"([^"]+)"`)
	reBash   = regexp.MustCompile(`"name":"Bash","input":\{"command":"((?:[^"\\]|\\.)*)"`)
	hitLimit = [][]byte{[]byte(`"error":"rate_limit"`), []byte("sage limit reached")}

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
			ts := match(reTS, line)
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
				said := 0
				for _, m := range reText.FindAllSubmatch(line, -1) {
					for _, phrase := range agreed {
						said += bytes.Count(m[1], phrase)
					}
				}
				for _, phrase := range agreed {
					n := bytes.Count(line, phrase)
					f.wreck.AbsolutelyRight += n
					f.wreck.RightInWork += n
				}
				f.wreck.RightInWork -= said
				cmds := reBash.FindAllSubmatch(line, -1)
				for _, m := range cmds {
					if riskyCmd.Match(m[1]) {
						f.wreck.RiskyCommands++
					}
				}
				for i, m := range reTool.FindAllSubmatch(line, -1) {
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

func match(re *regexp.Regexp, b []byte) string {
	if m := re.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}
