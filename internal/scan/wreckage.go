package scan

import (
	"bytes"
	"regexp"

	diskusage "github.com/thecloudranger/builderwrapped/internal/disk"
)

// Wreckage is the year's damage report: what went wrong and what was left behind.
type Wreckage struct {
	DiskFree        uint64 `json:"disk_free_bytes"`  // on the home volume, on wrap day
	DiskTotal       uint64 `json:"disk_total_bytes"` //
	DiskMachine     string `json:"disk_machine"`     // whose disk, when several machines are merged
	RiskyCommands   int    `json:"risky_commands"`   // rm -rf, git reset --hard, force pushes: typed or run by agents
	UsageLimits     int    `json:"usage_limits"`     // times a harness stopped at its usage limit
	NodeModules     int    `json:"node_modules"`     // repos still carrying a node_modules folder
	AbsolutelyRight int    `json:"absolutely_right"` // "you're absolutely right" anywhere in an agent's replies
	RightInWork     int    `json:"right_in_work"`    // of those, inside commands, files and thinking rather than said to you
	Vented          int    `json:"vented"`           // prompts matching the venting word list (swearing, "still doesn't work"...)
}

func (w *Wreckage) add(o Wreckage) {
	w.RiskyCommands += o.RiskyCommands
	w.UsageLimits += o.UsageLimits
	w.NodeModules += o.NodeModules
	w.AbsolutelyRight += o.AbsolutelyRight
	w.RightInWork += o.RightInWork
	w.Vented += o.Vented
}

// venting matches a prompt typed in frustration: swearing, or the phrases people type
// when an agent keeps getting it wrong. It runs on prompt text in memory, on this
// machine; only the count is kept. English only for now.
var venting = regexp.MustCompile(`(?i)\b(fuck\w*|shit\w*|wtf|ffs|omfg|bullshit|damn\w*|crap|what the hell|stupid|idiot\w*|useless)\b|still (not|doesn'?t|isn'?t|won'?t) work|why (did|would) you|i (told|asked) you|stop doing that|are you (kidding|serious)`)

// riskyCmd matches commands that destroy work if aimed wrong.
// risky reports a command that deletes or rewrites history; it needs rm or git to match.
func risky(cmd []byte) bool {
	return (bytes.Contains(cmd, []byte("rm")) || bytes.Contains(cmd, []byte("git"))) && riskyCmd.Match(cmd)
}

var riskyCmd = regexp.MustCompile(`\brm\s+-[a-zA-Z]*(rf|fr)|\bgit\s+reset\s+--hard|\bgit\s+push\b.*\s(--force|-f)\b`)

// disk reports free and total bytes on the volume holding path.
func disk(path string) (free, total uint64) {
	free, total, _ = diskusage.Usage(path)
	return free, total
}
