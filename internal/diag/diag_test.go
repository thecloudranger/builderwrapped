package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogHidesHomeAndRepoNames(t *testing.T) {
	home := filepath.Join(t.TempDir(), "jane")
	Start("test", home, []string{"--handle", "@jane", "--debug", "--handle=@jane"})
	repo := filepath.Join(home, "code", "client-x", "secret-project")
	Printf("git failed in %s", Repo(repo))
	Printf("reading %s", filepath.Join(home, ".claude", "history.jsonl"))

	path, err := Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	log := string(b)
	for _, leak := range []string{home, "secret-project", "client-x", "@jane"} {
		if strings.Contains(log, leak) {
			t.Errorf("log contains %q:\n%s", leak, log)
		}
	}
	for _, want := range []string{"~" + string(filepath.Separator) + ".claude", "repo-", "--handle <redacted>", "--handle=<redacted>", "builderwrapped test"} {
		if !strings.Contains(log, want) {
			t.Errorf("log is missing %q:\n%s", want, log)
		}
	}
}
