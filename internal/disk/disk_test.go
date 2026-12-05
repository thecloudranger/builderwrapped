package disk

import "testing"

func TestUsageOfTempDir(t *testing.T) {
	free, total, ok := Usage(t.TempDir())
	if !ok || total == 0 || free > total {
		t.Fatalf("Usage = %d free, %d total, ok %v", free, total, ok)
	}
}
