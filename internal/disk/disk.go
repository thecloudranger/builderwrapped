// Package disk reports free and total space on the volume holding a path.
package disk

// Usage returns free bytes (available to this user) and total bytes for the volume
// holding path. ok is false when the volume can't be read.
func Usage(path string) (free, total uint64, ok bool) { return usage(path) }
