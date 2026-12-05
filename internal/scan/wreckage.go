package scan

import (
	"regexp"
	"syscall"
)

// Wreckage is the year's damage report: what went wrong and what was left behind.
type Wreckage struct {
	DiskFree        uint64 `json:"disk_free_bytes"`  // on the home volume, on wrap day
	DiskTotal       uint64 `json:"disk_total_bytes"` //
	RiskyCommands   int    `json:"risky_commands"`   // rm -rf, git reset --hard, force pushes: typed or run by agents
	UsageLimits     int    `json:"usage_limits"`     // times a harness stopped at its usage limit
	NodeModules     int    `json:"node_modules"`     // repos still carrying a node_modules folder
	AbsolutelyRight int    `json:"absolutely_right"` // times an agent said "you're absolutely right"
}

func (w *Wreckage) add(o Wreckage) {
	w.RiskyCommands += o.RiskyCommands
	w.UsageLimits += o.UsageLimits
	w.NodeModules += o.NodeModules
	w.AbsolutelyRight += o.AbsolutelyRight
}

// riskyCmd matches commands that destroy work if aimed wrong.
var riskyCmd = regexp.MustCompile(`\brm\s+-[a-zA-Z]*(rf|fr)|\bgit\s+reset\s+--hard|\bgit\s+push\b.*\s(--force|-f)\b`)

// disk reports free and total bytes on the volume holding path.
func disk(path string) (free, total uint64) {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return 0, 0
	}
	return s.Bavail * uint64(s.Bsize), s.Blocks * uint64(s.Bsize)
}
