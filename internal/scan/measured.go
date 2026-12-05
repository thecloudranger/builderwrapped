package scan

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// measuredMonths returns the months for which token data still exists on disk:
// Claude Code transcripts, the stats-cache snapshot, and Codex session files.
// Months outside this set can only be rebuilt from activity (prompts, commits).
//
// Transcripts can be gigabytes, so only the head and tail of each file are read:
// the first and last timestamps bound the months the session covers.
func measuredMonths(o Options) (map[string]bool, Source) {
	src := Source{Name: "Agent token logs"}
	months := map[string]bool{}
	var seen []time.Time
	mark := func(t time.Time) {
		if inYear(t, o) {
			months[t.In(o.Loc).Format("2006-01")] = true
			seen = append(seen, t)
		}
	}

	files, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*.jsonl"))
	nested, _ := filepath.Glob(filepath.Join(o.Home, ".claude", "projects", "*", "*", "*.jsonl"))
	files = append(files, nested...)
	codex, _ := filepath.Glob(filepath.Join(o.Home, ".codex", "sessions", "*", "*", "*", "*.jsonl"))
	files = append(files, codex...)
	for _, f := range files {
		first, last, ok := headTailTimes(f)
		if !ok {
			continue
		}
		src.Items++
		for t := first; !t.After(last); t = t.AddDate(0, 0, 1) {
			mark(t)
		}
		mark(last)
	}

	// stats-cache.json: Claude Code's own daily rollup, frozen whenever it last ran.
	if b, err := os.ReadFile(filepath.Join(o.Home, ".claude", "stats-cache.json")); err == nil {
		var sc struct {
			DailyModelTokens []struct {
				Date string `json:"date"`
			} `json:"dailyModelTokens"`
		}
		if json.Unmarshal(b, &sc) == nil {
			for _, d := range sc.DailyModelTokens {
				if t, err := time.ParseInLocation("2006-01-02", d.Date, o.Loc); err == nil {
					mark(t)
					src.Items++
				}
			}
		}
	}
	src.Found = src.Items > 0
	span(&src, seen, o.Loc)
	return months, src
}

var tsField = regexp.MustCompile(`"timestamp":"([0-9]{4}-[0-9]{2}-[0-9]{2}T[^"]+)"`)

// headTailTimes finds the first timestamp in the first 256 KB of a JSONL file
// and the last timestamp in its final 256 KB.
func headTailTimes(path string) (first, last time.Time, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	const chunk = 256 << 10
	buf := make([]byte, chunk)
	n, _ := io.ReadFull(f, buf)
	head := buf[:n]
	m := tsField.FindSubmatch(head)
	if m == nil {
		return
	}
	first, err = time.Parse(time.RFC3339Nano, string(m[1]))
	if err != nil {
		return
	}
	last = first
	tail := head
	if fi, err := f.Stat(); err == nil && fi.Size() > chunk {
		if _, err := f.Seek(-chunk, io.SeekEnd); err == nil {
			n, _ = io.ReadFull(f, buf)
			tail = buf[:n]
		}
	}
	all := tsField.FindAllSubmatch(tail, -1)
	if len(all) > 0 {
		if t, err := time.Parse(time.RFC3339Nano, string(all[len(all)-1][1])); err == nil && t.After(first) {
			last = t
		}
	}
	return first, last, true
}
