//go:build js

package disk

// A browser has no disk to measure.
func usage(string) (free, total uint64, ok bool) { return 0, 0, false }
