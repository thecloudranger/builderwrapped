# builderwrapped

[![builderwrapped.com](https://img.shields.io/badge/site-builderwrapped.com-FF5B14?labelColor=0C1838)](https://builderwrapped.com)
[![CI](https://github.com/thecloudranger/builderwrapped/actions/workflows/ci.yml/badge.svg)](https://github.com/thecloudranger/builderwrapped/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/thecloudranger/builderwrapped?color=FF5B14&labelColor=0C1838)](https://github.com/thecloudranger/builderwrapped/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/thecloudranger/builderwrapped/total?color=FF5B14&labelColor=0C1838)](https://github.com/thecloudranger/builderwrapped/releases)
[![Stars](https://img.shields.io/github/stars/thecloudranger/builderwrapped?style=flat&color=FF5B14&labelColor=0C1838)](https://github.com/thecloudranger/builderwrapped/stargazers)
[![Local only](https://img.shields.io/badge/network_calls-none-2E7D5B?labelColor=0C1838)](#install)
[![License: MIT](https://img.shields.io/badge/license-MIT-FF5B14?labelColor=0C1838)](LICENSE)
[![skills.sh](https://skills.sh/b/thecloudranger/builderwrapped)](https://skills.sh/thecloudranger/builderwrapped)

Your year as an AI builder, rebuilt from what's on your machine: Claude Code, Codex, OpenCode, git and your shell.

Wrapped tools that read agent transcripts stop at 30 days, because Claude Code deletes transcripts after 30 days by default. builderwrapped also reads the prompt log, git history and shell history, so it can rebuild the months the transcripts no longer cover.

**Local only.** It reads timestamps, counts and sizes, never prompt or code text, and makes no network calls.

## Install

```sh
brew install --cask thecloudranger/tap/builderwrapped      # macOS and Linux
curl -fsSL https://builderwrapped.com/install.sh | sh  # macOS, Linux, Termux
go install github.com/thecloudranger/builderwrapped@latest # with Go
```

On Windows, in PowerShell:

```powershell
irm https://builderwrapped.com/install.ps1 | iex
```

Then run `builderwrapped`. It reads your year, draws the story and opens it in your browser.
`builderwrapped scan --json` prints the numbers without drawing anything.

Builds cover macOS, Linux and Windows on amd64 and arm64. The Linux binaries are static, so
they run on Android in Termux too. Both install scripts check each download against the
release's `checksums.txt`. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

On Windows, harness starts aren't counted, because PowerShell history has no timestamps.
Everything else (prompts, tokens, commits) is read as on macOS and Linux.

## Ask your agent

builderwrapped comes with a skill for coding agents (Claude Code, Codex, OpenCode, Cursor and
others). It runs builderwrapped, reads the numbers with their caveats and talks you through
your year, using only builderwrapped's output, never your prompt history:

```sh
npx skills add thecloudranger/builderwrapped
```

Then ask your agent "how did my year as an AI builder go?"

## Something looks wrong?

Run it again with `--debug`:

```sh
builderwrapped --debug
```

It saves `builderwrapped-debug-<time>.log` next to your story and prints where. The log has
counts, file sizes, timings and errors. Your home folder shows as `~`, your user name as
`<user>` and repo folders as short hashes; no prompt, command or code text goes in. Read it,
then attach it to an [issue](https://github.com/thecloudranger/builderwrapped/issues). If
builderwrapped fails or crashes, it saves the log without being asked.

Status: early. See [design/DESIGN.md](design/DESIGN.md) for the look.

## License

MIT, see [LICENSE](LICENSE). The bundled fonts are under the SIL Open Font License
(`internal/render/fonts/`), and the harness icons are covered by `internal/render/icons/NOTICE.md`.
