package scan

import (
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/thecloudranger/builderwrapped/internal/diag"
	"github.com/thecloudranger/builderwrapped/internal/sqlite"
)

// Antigravity's agent CLI (agy) keeps one SQLite file per session under
// ~/.gemini/antigravity-cli/conversations. Its rows hold protobuf messages with no
// published schema; the field numbers below were read from real sessions.
const (
	agyPrompt   = 14  // step_type of a prompt you typed
	agyToolCall = 132 // step_type of a tool call
)

func antigravityDir(home string) string { return filepath.Join(home, ".gemini", "antigravity-cli") }

// antigravityUsage reads prompt times, tool calls, and tokens per model from agy's
// session files. A step's metadata starts with the time it ran; each gen_metadata row
// is one model call with the model's id and its fresh input and output tokens. Calls
// carry no time of their own, so they count in the year of the session's last step.
func antigravityUsage(o Options) (usage, Source) {
	u, src := newUsage(), Source{Name: "Antigravity sessions"}
	files, _ := filepath.Glob(filepath.Join(antigravityDir(o.Home), "conversations", "*.db"))
	diag.Printf("antigravity: %s, %d session files", diag.File(antigravityDir(o.Home)), len(files))
	for _, f := range files {
		db, ok := openDB(f, "antigravity")
		if !ok {
			continue
		}
		var sess session
		var last time.Time
		err := db.Rows("steps", func(r sqlite.Row) bool {
			t, ok := pbTime(pbField(blob(r["metadata"]), 1))
			if !ok {
				return true
			}
			if t.After(last) {
				last = t
			}
			if !inYear(t, o) {
				return true
			}
			sess.at(t)
			switch kind, _ := r["step_type"].(int64); kind {
			case agyPrompt:
				u.prompts = append(u.prompts, t)
			case agyToolCall:
				call := pbField(pbField(blob(r["step_payload"]), 5), 4)
				if m := toolMode(string(pbField(call, 2)), string(pbField(call, 3))); m >= 0 {
					sess.tools[m]++
				}
			}
			return true
		})
		if err != nil {
			diag.Printf("antigravity: %s: steps: %v", filepath.Base(f), err)
		}
		if inYear(last, o) && db.HasTable("gen_metadata") {
			db.Rows("gen_metadata", func(r sqlite.Row) bool {
				call := pbField(blob(r["data"]), 1)
				model := string(pbField(call, 19)) // e.g. gemini-4-neon; 21 is the display name
				if model == "" {
					model = string(pbField(call, 21))
				}
				use := pbField(call, 4) // 1 fresh input, 2 cache reads, 3 output
				if model != "" {
					u.tokens[model] += int64(pbVarint(use, 1) + pbVarint(use, 3))
				}
				return true
			})
		}
		db.Close()
		if !sess.last.IsZero() {
			src.Items++
			u.labour.add(&sess)
		}
	}
	src.Found = src.Items > 0
	span(&src, u.prompts, o.Loc)
	u.wreck.Vented = antigravityVented(o)
	return u, src
}

// antigravityVented counts the prompts in agy's prompt log that vent. Text is matched and dropped.
func antigravityVented(o Options) (n int) {
	forEachLine(filepath.Join(antigravityDir(o.Home), "history.jsonl"), func(line []byte) {
		var row struct {
			Display   string `json:"display"`
			Timestamp int64  `json:"timestamp"`
			Type      string `json:"type"`
		}
		if json.Unmarshal(line, &row) == nil && row.Type != "slash_command" &&
			inYear(time.UnixMilli(row.Timestamp), o) && venting.MatchString(row.Display) {
			n++
		}
	})
	return n
}

// blob reads a SQLite value stored as a blob (or, rarely, as text).
func blob(v any) []byte {
	switch x := v.(type) {
	case []byte:
		return x
	case string:
		return []byte(x)
	}
	return nil
}

// pbEach calls fn for each top-level field of a protobuf message: its number and
// either its varint value or its length-delimited bytes. It stops at the first
// malformed field or when fn returns false.
func pbEach(b []byte, fn func(num int, v uint64, data []byte) bool) {
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return
		}
		b = b[n:]
		num, wire := int(key>>3), key&7
		var v uint64
		var data []byte
		switch wire {
		case 0:
			v, n = binary.Uvarint(b)
			if n <= 0 {
				return
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return
			}
			v, b = binary.LittleEndian.Uint64(b), b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return
			}
			data, b = b[n:n+int(l)], b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return
			}
			v, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		default:
			return
		}
		if !fn(num, v, data) {
			return
		}
	}
}

// pbField returns the bytes of the first length-delimited field numbered num.
func pbField(b []byte, num int) (out []byte) {
	pbEach(b, func(n int, _ uint64, data []byte) bool {
		if n == num && data != nil {
			out = data
			return false
		}
		return true
	})
	return out
}

// pbVarint returns the first varint field numbered num, or 0.
func pbVarint(b []byte, num int) (out uint64) {
	pbEach(b, func(n int, v uint64, data []byte) bool {
		if n == num && data == nil {
			out = v
			return false
		}
		return true
	})
	return out
}

// pbTime reads a google.protobuf.Timestamp: seconds in field 1, nanoseconds in 2.
func pbTime(b []byte) (time.Time, bool) {
	s := pbVarint(b, 1)
	if s == 0 {
		return time.Time{}, false
	}
	return time.Unix(int64(s), int64(pbVarint(b, 2))), true
}
