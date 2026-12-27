package sqlite

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The reader is checked against the sqlite3 command: it builds a database with rows that
// overflow onto extra pages, an INTEGER PRIMARY KEY, NULLs, reals and blobs, and a WAL that
// holds committed rows not yet copied into the main file.
func TestAgainstSQLite(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not installed")
	}
	db := filepath.Join(t.TempDir(), "t.db")
	script := `
pragma journal_mode=wal;
pragma wal_autocheckpoint=0;
create table ` + "`msg`" + ` (` + "`id`" + ` integer primary key, ` + "`role`" + ` text not null, n real, b blob, ` + "`data`" + ` text,
  constraint c1 check (n >= 0));
with recursive i(x) as (select 1 union all select x+1 from i where x < 3000)
insert into msg(role, n, b, data) select case x % 3 when 0 then 'user' else 'assistant' end, x * 0.5,
  case when x % 7 = 0 then null else randomblob(x % 50) end, printf('%.*c', (x * 37) % 9000, 'x') from i;
create table later (k text primary key, v text) without rowid;
`
	cmd := exec.Command("sqlite3", db)
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlite3: %v %s", err, out)
	}
	// Committed after the WAL settles, so these rows exist only in db-wal.
	if out, err := exec.Command("sqlite3", db, "pragma wal_autocheckpoint=0; insert into msg(role, data) values ('user', 'only in the wal');").CombinedOutput(); err != nil {
		t.Fatalf("sqlite3: %v %s", err, out)
	}
	want, _ := exec.Command("sqlite3", db, "select count(*), sum(role='user'), sum(length(data)), sum(n), count(b), max(id) from msg").Output()

	d, err := Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.HasTable("later") {
		t.Error("WITHOUT ROWID tables should be left out")
	}
	var rows, users, dataLen, withBlob int
	var sumN float64
	var maxID int64
	sawWAL := false
	err = d.Rows("msg", func(r Row) bool {
		rows++
		if r["role"] == "user" {
			users++
		}
		s, _ := r["data"].(string)
		dataLen += len(s)
		if s == "only in the wal" {
			sawWAL = true
		}
		switch v := r["n"].(type) { // SQLite stores whole REAL values as integers
		case float64:
			sumN += v
		case int64:
			sumN += float64(v)
		}
		if r["b"] != nil {
			withBlob++
		}
		maxID = max(maxID, r["id"].(int64))
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%d|%d|%d|%.1f|%d|%d", rows, users, dataLen, sumN, withBlob, maxID)
	if strings.TrimSpace(string(want)) != got {
		t.Errorf("sqlite3 says %s, reader says %s", strings.TrimSpace(string(want)), got)
	}
	if !sawWAL {
		t.Error("the row committed only to the WAL was not read")
	}
}
