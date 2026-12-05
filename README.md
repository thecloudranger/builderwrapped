# builderwrapped

Your year as an AI builder, rebuilt from what's on your machine: Claude Code, Codex, OpenCode, git and your shell.

Wrapped tools that read agent transcripts stop at 30 days, because Claude Code deletes transcripts after 30 days by default. builderwrapped also reads the prompt log, git history and shell history, so it can rebuild the months the transcripts no longer cover.

**Local only.** It reads timestamps, counts and sizes, never prompt or code text, and makes no network calls.

## Install

```sh
brew install --cask thecloudranger/tap/builderwrapped      # macOS and Linux
curl -fsSL https://builderwrapped.pages.dev/install.sh | sh  # macOS, Linux, Termux
npx builderwrapped                                         # with Node 18+
go install github.com/thecloudranger/builderwrapped@latest # with Go
```

Then run `builderwrapped`. It reads your year, draws the story and opens it in your browser.
`builderwrapped scan --json` prints the numbers without drawing anything.

Builds cover macOS and Linux on amd64 and arm64. The Linux binaries are static, so they run
on Android in Termux too. `install.sh` and `npx` check each download against the release's
`checksums.txt`. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

Status: early. See [design/DESIGN.md](design/DESIGN.md) for the look.

## License

MIT, see [LICENSE](LICENSE). The bundled fonts are under the SIL Open Font License
(`internal/render/fonts/`), and the harness icons are covered by `internal/render/icons/NOTICE.md`.
