package scan

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// pb builds protobuf bytes for tests: varints for uint64 values, length-delimited for []byte and string.
func pb(fields ...any) []byte {
	var b []byte
	for i := 0; i < len(fields); i += 2 {
		num := uint64(fields[i].(int))
		switch v := fields[i+1].(type) {
		case int:
			b = binary.AppendUvarint(b, num<<3)
			b = binary.AppendUvarint(b, uint64(v))
		case string:
			b = binary.AppendUvarint(b, num<<3|2)
			b = binary.AppendUvarint(b, uint64(len(v)))
			b = append(b, v...)
		case []byte:
			b = binary.AppendUvarint(b, num<<3|2)
			b = binary.AppendUvarint(b, uint64(len(v)))
			b = append(b, v...)
		}
	}
	return b
}

func TestAntigravityUsage(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	h := t.TempDir()
	db := filepath.Join(h, ".gemini", "antigravity-cli", "conversations", "c.db")
	os.MkdirAll(filepath.Dir(db), 0o755)
	at := func(s string) string {
		ts, _ := time.Parse(time.RFC3339, s)
		return hex.EncodeToString(pb(1, pb(1, int(ts.Unix()))))
	}
	edit := hex.EncodeToString(pb(5, pb(4, pb(2, "edit_file", 3, `{"path":"a.go"}`))))
	call := func(model string, in, cached, out int) string {
		return hex.EncodeToString(pb(1, pb(4, pb(1, in, 2, cached, 3, out), 19, model)))
	}
	sql := "create table steps (idx integer primary key, step_type integer, metadata blob, step_payload blob);" +
		"create table gen_metadata (idx integer primary key, data blob);" +
		"insert into steps values (0, 14, X'" + at("2026-12-24T06:00:00Z") + "', null);" +
		"insert into steps values (1, 132, X'" + at("2026-12-24T06:01:00Z") + "', X'" + edit + "');" +
		"insert into steps values (2, 14, X'" + at("2026-12-24T06:05:00Z") + "', null);" +
		"insert into steps values (3, 14, X'" + at("2025-12-31T23:00:00Z") + "', null);" +
		"insert into gen_metadata values (0, X'" + call("gemini-4-neon", 1000, 9000, 200) + "');" +
		"insert into gen_metadata values (1, X'" + call("gemini-3.7-flash", 50, 0, 10) + "');"
	if out, err := exec.Command("sqlite3", db, sql).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	u, src := antigravityUsage(opts(h))
	got := u.harness("Antigravity")
	if got.Prompts != 2 || got.Tokens != 1260 || !src.Found || src.Items != 1 {
		t.Errorf("prompts %d tokens %d found %v items %d; want 2, 1260, true, 1", got.Prompts, got.Tokens, src.Found, src.Items)
	}
	if top, _ := got.Top(); top.Model != "gemini-4-neon" || top.Tokens != 1200 {
		t.Errorf("top model %+v; want gemini-4-neon with 1200", top)
	}
}
