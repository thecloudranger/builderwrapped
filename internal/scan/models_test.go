package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func opts(home string) Options { return Options{Home: home, Year: 2026, Loc: time.UTC} }

func TestClaudeUsageJoinsCacheAndTranscripts(t *testing.T) {
	h := t.TempDir()
	write(t, filepath.Join(h, ".claude", "stats-cache.json"),
		`{"dailyModelTokens":[{"date":"2025-12-31","tokensByModel":{"claude-old":999}},{"date":"2026-05-17","tokensByModel":{"claude-sonnet-4-6":100}}]}`)
	// One reply split over two lines (same id, counted once), one reply from before the
	// cache ended (the cache already has it), and a synthetic message that is not a model.
	write(t, filepath.Join(h, ".claude", "projects", "-x", "s.jsonl"),
		`{"type":"assistant","timestamp":"2026-11-27T10:00:00Z","message":{"id":"msg_1","model":"claude-opus-5-5","usage":{"input_tokens":2,"cache_creation_input_tokens":20,"cache_read_input_tokens":5000,"output_tokens":300}}}
{"type":"assistant","timestamp":"2026-11-27T10:00:01Z","message":{"id":"msg_1","model":"claude-opus-5-5","usage":{"input_tokens":2,"cache_creation_input_tokens":20,"cache_read_input_tokens":5000,"output_tokens":300}}}
{"type":"assistant","timestamp":"2026-05-10T10:00:00Z","message":{"id":"msg_0","model":"claude-sonnet-4-6","usage":{"input_tokens":1,"output_tokens":1}}}
{"type":"assistant","timestamp":"2026-11-27T11:00:00Z","message":{"id":"msg_2","model":"<synthetic>","usage":{"input_tokens":0,"output_tokens":0}}}
`)
	u, _ := claudeUsage(opts(h))
	h2 := u.harness("Claude Code")
	if h2.Tokens != 422 {
		t.Errorf("tokens = %d, want 422 (100 from cache + 2+20+300 from one reply; cache reads excluded)", h2.Tokens)
	}
	if top, _ := h2.Top(); top.Model != "claude-opus-5-5" {
		t.Errorf("top model = %q, want claude-opus-5-5", top.Model)
	}
	if len(h2.Models) != 2 {
		t.Errorf("models = %v, want opus-5-5 and sonnet-4-6 only", h2.Models)
	}
}

func TestCodexUsage(t *testing.T) {
	h := t.TempDir()
	write(t, filepath.Join(h, ".codex", "sessions", "2026", "11", "02", "a.jsonl"),
		`{"timestamp":"2026-11-02T09:00:00Z","type":"turn_context","payload":{"model":"gpt-5.6-sol"}}
{"timestamp":"2026-11-02T09:00:05Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":1000,"cached_input_tokens":800,"output_tokens":50}}}}
{"timestamp":"2026-11-02T09:01:00Z","type":"turn_context","payload":{"model":"gpt-6.1-sol"}}
{"timestamp":"2026-11-02T09:01:05Z","type":"event_msg","payload":{"type":"token_count","info":null}}
{"timestamp":"2026-11-02T09:01:06Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":10,"cached_input_tokens":0,"output_tokens":5}}}}
`)
	u, src := codexUsage(opts(h))
	got := u.harness("Codex")
	if got.Prompts != 2 || got.Tokens != 265 || !src.Found {
		t.Errorf("prompts %d tokens %d found %v; want 2, 265 (250 + 15), true", got.Prompts, got.Tokens, src.Found)
	}
}

func TestOpenCodeUsage(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	h := t.TempDir()
	db := filepath.Join(h, ".local", "share", "opencode", "opencode.db")
	os.MkdirAll(filepath.Dir(db), 0o755)
	ms := func(s string) string {
		tm, _ := time.Parse(time.RFC3339, s)
		return itoa(tm.UnixMilli())
	}
	sql := `create table message (id text primary key, session_id text, time_created integer, time_updated integer, data text);
insert into message values ('1','s',` + ms("2026-10-01T10:00:00Z") + `,0,'{"role":"user"}');
insert into message values ('2','s',` + ms("2026-10-01T10:00:09Z") + `,0,'{"role":"assistant","modelID":"deepseek-v4.1-flash","tokens":{"input":70,"output":30,"cache":{"read":9999}}}');
insert into message values ('3','s',` + ms("2025-10-01T10:00:00Z") + `,0,'{"role":"user"}');
create table session_message (id text primary key, session_id text, type text, seq integer, time_created integer, time_updated integer, data text);
insert into session_message values ('1','s','user',1,` + ms("2026-10-01T10:00:00Z") + `,0,'{"text":"copied from message"}');
insert into session_message values ('4','s','user',2,` + ms("2026-11-01T10:00:00Z") + `,0,'{"text":"new"}');
insert into session_message values ('5','s','assistant',3,` + ms("2026-11-01T10:00:05Z") + `,0,'{"model":{"id":"glm-5"},"tokens":{"input":20,"output":5}}');
insert into session_message values ('6','s','idle',4,` + ms("2026-11-01T10:00:06Z") + `,0,'{}');`
	if out, err := exec.Command("sqlite3", db, sql).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	u, _ := opencodeUsage(opts(h))
	got := u.harness("OpenCode")
	// Old and new tables are both read; message 1 is in both and counts once.
	if got.Prompts != 2 || got.Tokens != 125 {
		t.Errorf("prompts %d tokens %d; want 2, 125 (100 + 25)", got.Prompts, got.Tokens)
	}
}

func TestCursorUsage(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	h := t.TempDir()
	db := filepath.Join(h, "Library", "Application Support", "Cursor", "User", "globalStorage", "state.vscdb")
	if runtime.GOOS == "linux" {
		db = filepath.Join(h, ".config", "Cursor", "User", "globalStorage", "state.vscdb")
	}
	os.MkdirAll(filepath.Dir(db), 0o755)
	sql := `create table cursorDiskKV (key text unique on conflict replace, value blob);
insert into cursorDiskKV values ('bubbleId:c:1', '{"type":1,"createdAt":"2026-03-17T09:42:57.000Z"}');
insert into cursorDiskKV values ('bubbleId:c:2', '{"type":2,"createdAt":"2026-03-17T09:43:10.000Z","modelInfo":{"modelName":"composer-1.5"},"tokenCount":{"inputTokens":300,"outputTokens":40}}');
insert into cursorDiskKV values ('bubbleId:c:3', '{"type":1,"createdAt":"2025-12-31T09:00:00.000Z"}');
insert into cursorDiskKV values ('bubbleId:c:4', '{"type":1}');
insert into cursorDiskKV values ('composerData:c', '{"createdAt":1773740577000}');`
	if out, err := exec.Command("sqlite3", db, sql).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	u, src := cursorUsage(opts(h))
	got := u.harness("Cursor")
	if got.Prompts != 1 || got.Tokens != 340 || !src.Found {
		t.Errorf("prompts %d tokens %d found %v; want 1, 340, true", got.Prompts, got.Tokens, src.Found)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestTranscriptsCountWreckage(t *testing.T) {
	h := t.TempDir()
	reply := func(id, text, cmd string) string {
		return `{"type":"assistant","timestamp":"2026-11-27T10:00:00Z","message":{"id":"` + id + `","model":"claude-opus-5-5","content":[{"type":"text","text":"` + text + `"},{"type":"tool_use","id":"toolu_` + id + `","name":"Bash","input":{"command":"` + cmd + `"}}],"usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"
	}
	limit := `{"type":"system","subtype":"informational","content":"Usage limit reached · set to continue automatically at 9:40pm","timestamp":"2026-12-04T17:58:34Z"}` + "\n"
	body := reply("msg_1", "You're absolutely right, sorry.", "rm -rf build") +
		reply("msg_2", "Done.", "ls -la") +
		reply("msg_3", "you're absolutely right", `git push --force origin main`) +
		reply("msg_3", "you're absolutely right", `git push --force origin main`) + // copied by a resumed session
		limit + limit // repeated while the session waits
	write(t, filepath.Join(h, ".claude", "projects", "-x", "s.jsonl"), body)
	f := readTranscripts(opts(h), "")
	w := f.wreck
	if w.AbsolutelyRight != 2 || w.RiskyCommands != 2 || distinctHours(f.limits) != 1 {
		t.Errorf("got %+v and %d limits; want 2 absolutely right, 2 risky, 1 usage limit", w, distinctHours(f.limits))
	}
}

func TestRiskyCmd(t *testing.T) {
	for cmd, want := range map[string]bool{
		"rm -rf node_modules":            true,
		"rm -fr /tmp/x":                  true,
		"sudo rm -Rrf x":                 true,
		"git reset --hard HEAD~1":        true,
		"git push -f origin main":        true,
		"git push origin main --force":   true,
		"rm file.txt":                    false,
		"git reset --soft HEAD~1":        false,
		"git push origin feature/format": false,
	} {
		if got := riskyCmd.MatchString(cmd); got != want {
			t.Errorf("riskyCmd(%q) = %v, want %v", cmd, got, want)
		}
	}
}

func TestMaterialsSortsFilesByKind(t *testing.T) {
	var m Materials
	for _, row := range [][2]string{
		{"120", "main.go"}, {"30", "site/index.html"}, {"40", "README.md"}, {"9", "config.yaml"},
		{"-", "shot.png"}, {"9000", "data/big.json"}, {"500", "package-lock.json"},
		{"80", "node_modules/x/index.js"}, {"5", "src/{old.ts => new.ts}"}, {"7", "LICENSE"},
	} {
		m.addFile(row[0], row[1])
	}
	want := Materials{Code: 155, Docs: 40, Data: 9 + fileLineCap, Media: 1}
	if m != want {
		t.Errorf("got %+v, want %+v", m, want)
	}
}

func TestSessionModeFollowsWhatTheAgentDid(t *testing.T) {
	for _, c := range []struct {
		tools []string
		cmds  []string
		want  string
	}{
		{[]string{"Read", "Edit", "Edit", "WebSearch"}, nil, "Building"},
		{[]string{"WebSearch", "WebFetch", "Edit"}, nil, "Research"},
		{[]string{"Bash", "Bash", "Edit"}, []string{"go test ./...", "npm test"}, "Testing"},
		{[]string{"mcp__claude-in-chrome__computer"}, nil, "Testing"},
		{[]string{"Bash"}, []string{"cat > main.go <<EOF"}, "Building"},
		{[]string{"Read", "Grep"}, nil, "Planning"},
	} {
		var s session
		for i, name := range c.tools {
			cmd := ""
			if i < len(c.cmds) {
				cmd = c.cmds[i]
			}
			if m := toolMode(name, cmd); m >= 0 {
				s.tools[m]++
			}
		}
		if got := Modes[s.mode()]; got != c.want {
			t.Errorf("%v: got %s, want %s", c.tools, got, c.want)
		}
	}
}
