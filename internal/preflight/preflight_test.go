package preflight

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNoHarnessFails(t *testing.T) {
	h := t.TempDir()
	r := Run(h, filepath.Join(h, "out"))
	if r.OK() {
		t.Fatal("a home with no harness data should fail preflight")
	}
}

func TestClaudeOnlyPasses(t *testing.T) {
	h := t.TempDir()
	os.MkdirAll(filepath.Join(h, ".claude"), 0o755)
	r := Run(h, filepath.Join(h, "out"))
	if !r.OK() {
		t.Fatalf("Claude Code alone should be enough: %+v", r.Checks)
	}
	if _, err := os.Stat(filepath.Join(h, "out")); err != nil {
		t.Error("preflight should create the output folder")
	}
}
