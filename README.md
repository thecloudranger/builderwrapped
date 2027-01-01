<p align="center">
  <a href="https://builderwrapped.com">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/assets/logo-dark.png">
      <img alt="builderwrapped" src=".github/assets/logo-light.png" width="560">
    </picture>
  </a>
</p>

<h3 align="center">Your year as an AI builder, rebuilt from what's on your machine.</h3>

<p align="center">Claude Code, Codex, OpenCode, Cursor, Antigravity, git and your shell. Nothing leaves your computer.</p>

<p align="center">
  <a href="https://builderwrapped.com"><b>builderwrapped.com</b></a> ·
  <a href="#install">Install</a> ·
  <a href="https://builderwrapped.com/demo/">See a demo year</a> ·
  <a href="#ask-your-agent">Ask your agent</a> ·
  <a href="https://github.com/thecloudranger/builderwrapped/issues">Issues</a>
</p>

<p align="center">Made in Saudi Arabia 🇸🇦 by <a href="https://github.com/thecloudranger">thecloudranger</a></p>

<p align="center">
  <a href="https://github.com/thecloudranger/builderwrapped/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/thecloudranger/builderwrapped?color=FF5B14&labelColor=0C1838"></a>
  <a href="https://github.com/thecloudranger/builderwrapped/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/thecloudranger/builderwrapped/total?color=FF5B14&labelColor=0C1838"></a>
  <a href="https://github.com/thecloudranger/builderwrapped/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/thecloudranger/builderwrapped/actions/workflows/ci.yml/badge.svg"></a>
  <a href="#install"><img alt="Network calls: none" src="https://img.shields.io/badge/network_calls-none-2E7D5B?labelColor=0C1838"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-FF5B14?labelColor=0C1838"></a>
  <a href="https://github.com/thecloudranger/builderwrapped/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/thecloudranger/builderwrapped?style=flat&color=FF5B14&labelColor=0C1838"></a>
  <a href="https://skills.sh/thecloudranger/builderwrapped"><img alt="skills.sh" src="https://skills.sh/b/thecloudranger/builderwrapped"></a>
</p>

<p align="center">
  <a href="https://builderwrapped.com/demo/"><img alt="The cover sheet of a demo year: 7,385 prompts, 2,152 commits, a month-by-month chart" src="site/demo/sheets/0-cover.svg" width="900"></a>
</p>

Wrapped tools that read agent transcripts stop at 30 days, because Claude Code deletes transcripts after 30 days by default. builderwrapped also reads the prompt log, git history and shell history, so it can rebuild the months the transcripts no longer cover.

**Local only.** It keeps timestamps, counts and sizes. It scans your prompts and agent replies in memory to count a few phrases (swearing, "you're absolutely right"), keeps only those counts, never reads your code, and makes no network calls.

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

<p align="center"><img alt="builderwrapped reads Claude Code, Codex, OpenCode, your git repos and shell history on your computer, keeps only timestamps, counts and sizes, writes a story, sheets and numbers to ~/builderwrapped, and opens the story in your browser. No network calls." src=".github/assets/how-it-works.svg" width="900"></p>

Using Claude Code, Codex, OpenCode or Cursor? Add the skill with
`npx skills add thecloudranger/builderwrapped` and ask your agent what your year looked
like ([more](#ask-your-agent)).

## Usage

| You want | Run |
|---|---|
| Your year, drawn | `builderwrapped` |
| Commits look low (repos outside `~/code`, `~/dev`, `~/projects` and similar) | `builderwrapped --roots ~/work,~/clients` |
| Your name on the cards | `builderwrapped --handle @you` |
| A Friday-Saturday weekend (guessed from your time zone) | `builderwrapped --weekend fri-sat` |
| Another computer in the same year | run it there, copy its `builderwrapped-2026.json` here, then `builderwrapped --add builderwrapped-2026.json` |
| Different paper | `builderwrapped --stock riso` (`mixed`, `cyanotype`, `whiteprint`, `riso`, `night`, `kraft`) |
| Name your repos on the sites card | `builderwrapped --repo-names`, or tick "Show repo names" on the story page. Off by default: the card says repo A, repo B, and names are never saved to the year's file |
| Leave a card out of the set | untick "In the set" under it on the story page; the set video, carousel and images skip it and the rest renumber |
| Another language | `builderwrapped --lang ar` (`ar`, `ja`, `ko`, `zh`) |
| Just the numbers | `builderwrapped scan --json` |
| Something looks off | `builderwrapped --debug` (a log with counts and errors, no prompt text) |

It writes to `~/builderwrapped/` (change it with `--out`):

```
builderwrapped-2026.html   your story, with every sheet
builderwrapped-2026.json   the numbers
builderwrapped-2026/       each sheet as an SVG
```

Other options: `--year`, `--no-open`, `--plain`, `--machine`, `--home`. `builderwrapped help`
shows all of them.

## Platforms

Builds cover macOS, Linux and Windows on amd64 and arm64. The Linux binaries are static, so
they run on Android in Termux too. Both install scripts check each download against the
release's `checksums.txt`. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

On Windows, harness starts aren't counted, because PowerShell history has no timestamps.
Everything else (prompts, tokens, commits) is read as on macOS and Linux.

## Security

- **No network calls.** The build contains no networking code. In a clone,
  `go list -deps . | grep -xE 'net|net/http|crypto/tls'` prints nothing.
- **Counts, not text.** It reads timestamps, counts and sizes. The few things it tallies
  (risky commands, "You're absolutely right", frustrated prompts) are matched in memory
  and only the count is kept.
- **Checked downloads.** Every release has a `checksums.txt`, which both install scripts
  check. To check a download yourself: `shasum -a 256 -c checksums.txt --ignore-missing`.
  `go install` is checked by Go's checksum database.
- **What the website counts.** Downloads of `install.sh` and `install.ps1`, and each year
  drawn on the browser page, add 1 to a daily total with the visitor's country. Nothing
  else is stored: no IP address, no ID, no cookie. The command line tool never calls it.
  The code is in [`functions/`](functions/).
- **The agent skill installs nothing.** It checks that `builderwrapped` is on your PATH
  and otherwise points you to [Install](#install).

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

Status: early. See [design/DESIGN.md](design/DESIGN.md) for the look, and [CONTRIBUTING.md](CONTRIBUTING.md) to fix or add something.

## Updates

- **2026-12-07:** The skills.sh audits dated Dec 5 rated the agent skill high risk for
  install lines that piped a downloaded script into a shell. Those lines came out in
  v0.1.2, and the skill now installs nothing (#15): it checks that builderwrapped is on
  your PATH and otherwise points you to [Install](#install). [Security](#security) shows
  how to check the rest.

## License

MIT, see [LICENSE](LICENSE). The bundled fonts are under the SIL Open Font License
(`internal/render/fonts/`), and the harness icons are covered by `internal/render/icons/NOTICE.md`.
