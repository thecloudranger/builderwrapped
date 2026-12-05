# builderwrapped

Your year as an AI builder, rebuilt from what's on your machine: Claude Code, Codex, OpenCode, git and your shell.

Wrapped tools that read agent transcripts stop at 30 days, because Claude Code deletes transcripts after 30 days by default. builderwrapped also reads the prompt log, git history and shell history, so it can rebuild the months the transcripts no longer cover.

**Local only.** It reads timestamps, counts and sizes, never prompt or code text, and makes no network calls.

```sh
go run github.com/thecloudranger/builderwrapped@latest scan   # summary
go run github.com/thecloudranger/builderwrapped@latest scan --json
```

Status: early. See [design/DESIGN.md](design/DESIGN.md) for the look.
