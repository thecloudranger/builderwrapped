package scan

import (
	"bytes"
	"hash/fnv"
	"path/filepath"
	"regexp"
	"strconv"
)

// transcriptFacts is what one pass over Claude Code's transcripts yields.
type transcriptFacts struct {
	tokens map[string]int64 // model -> tokens, for replies after the stats cache ends
	wreck  Wreckage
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
	reBash  = regexp.MustCompile(`"name":"Bash","input":\{"command":"((?:[^"\\]|\\.)*)"`)
	reLimit = regexp.MustCompile(`"content":"((?:Claude AI )?[Uu]sage limit reached[^"]*)"`)

	isReply  = []byte(`"type":"assistant"`)
	isNotice = []byte(`"type":"system"`)
	agreed   = [][]byte{[]byte("You're absolutely right"), []byte("you're absolutely right")}
)

// readTranscripts reads every Claude Code transcript once. Lines can hold whole files,
// so it matches the few fields it needs instead of decoding JSON, and looks only at
// replies and system notices. Text is matched, counted and dropped: nothing is kept.
//
// A reply split over several lines (thinking, text, tool calls) repeats its message id
// and token usage on each line, so tokens are counted once per id while phrases and
// commands are counted on every distinct line. Usage limit notices repeat while a session
// waits, so each distinct notice counts once.
func readTranscripts(o Options, cacheEnd string) transcriptFacts {
	f := transcriptFacts{tokens: map[string]int64{}}
	year := strconv.Itoa(o.Year)
	replies, limits := map[string]bool{}, map[string]bool{}
	seenLine := map[uint64]bool{} // resumed sessions copy earlier lines into a new file
	files, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*.jsonl"))
	nested, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*", "*.jsonl"))
	for _, path := range append(files, nested...) {
		forEachLine(path, func(line []byte) {
			ts := match(reTS, line)
			if len(ts) < 10 || ts[:4] != year {
				return
			}
			switch {
			case bytes.Contains(line, isReply):
				h := fnv.New64a()
				h.Write(line)
				if seenLine[h.Sum64()] {
					return
				}
				seenLine[h.Sum64()] = true
				for _, phrase := range agreed {
					f.wreck.AbsolutelyRight += bytes.Count(line, phrase)
				}
				for _, m := range reBash.FindAllSubmatch(line, -1) {
					if riskyCmd.Match(m[1]) {
						f.wreck.RiskyCommands++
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
			case bytes.Contains(line, isNotice):
				if notice := match(reLimit, line); notice != "" && !limits[ts[:10]+notice] {
					limits[ts[:10]+notice] = true
					f.wreck.UsageLimits++
				}
			}
		})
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
