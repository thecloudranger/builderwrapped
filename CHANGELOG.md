# Changelog

All notable changes to builderwrapped are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and builderwrapped uses
[Semantic Versioning](https://semver.org/).

Each release lists what changed for someone running it, under Added, Changed, Fixed or
Removed. Internal refactors and test-only changes are left out.

## [0.4.0] - 2026-12-27

### Added
- A browser version at builderwrapped.com/wrap: pick your agent folders and it draws the
  sheets in the tab, with the same scan as the CLI. Nothing is uploaded. It can't read git.
- Cursor: prompts and models from Cursor's chat history.
- Antigravity: prompts, models and tokens from the agy CLI's sessions in
  ~/.gemini/antigravity-cli, and `agy` launches from shell history.

### Changed
- OpenCode no longer needs the `sqlite3` command. builderwrapped reads the database itself.
- The scan is about a third faster on large Claude Code folders.

### Fixed
- OpenCode: messages from newer versions (October 2026 onwards) were missed, because they are
  stored in a different table.

## [0.3.5] - 2026-12-11

### Added

- One line at the end of a run asking for a GitHub star if the story got your year right.

### Fixed

- `--help`, the README and the site said builderwrapped never reads your prompts. It does
  scan prompts and agent replies in memory to count a few phrases (swearing, "you're
  absolutely right"); only the counts are kept and nothing leaves the machine. The wording
  now says so.

## [0.3.4] - 2026-12-09

### Changed
- The terminal UI runs on Bubble Tea v2.3.0, Lip Gloss v2 and Bubbles v2. Only the lines
  that change are redrawn, and the dim grey now matches light and dark terminal backgrounds.

## [0.3.3] - 2026-12-08

### Changed

- "You kept coming back" card: a space between the big number and "days", a "Total"
  heading over the day counts, and the repo list sorted by total days with commits.

## [0.3.2] - 2026-12-08

### Added

- A new card on kraft paper, "You kept coming back": the longest a repo sat untouched
  before you went back to it, how many repos you started and how many are still alive,
  and your most active repos as twelve-month strips. Repos show as repo A, repo B
  unless you pass `--repo-names` or tick "Show repo names" on the story page. Names
  are never saved to the year's file.
- `--stock kraft` puts every card on kraft paper.
- "In the set" under each card on the story page. Untick it to leave that card out of
  the set video, carousel and images; the rest renumber.

### Changed

- The card for a year read from several computers is now called "The machines".

## [0.3.1] - 2026-12-08

### Added

- The set video opens on a title, "My year with AI coding agents" with the year and
  your `--handle` on a badge, and ends on the builderwrapped mark with "Get yours from
  builderwrapped.com", so the video carries the link wherever it's shared.
- The story page has your year written up as a post, ready to paste into WhatsApp,
  LinkedIn, X or anywhere, with a Copy button. Edit it in the box before copying.

### Changed

- "4 images for X" is now "All images": every sheet in the set as its own numbered PNG,
  at post or story size, so you pick what to post.

## [0.3.0] - 2026-12-07

### Added

- `--lang` draws the cards in Arabic, Japanese, Korean or Chinese (`ar`, `ja`, `ko`,
  `zh`). English stays the default.
- `--help` explains how to start: the one command to run, what to try next (`--roots`,
  `--handle`, `--add`, `--debug`) and where the story is written. `builderwrapped help`
  prints the same.
- The agent skill is pointed to where people start: under the install command on the
  site and in the README, in `--help`, and in the line printed when a run finishes.
- `--weekend` (sat-sun, fri-sat, thu-fri, fri, sun) sets which days count as the
  weekend on the shift log. It's guessed from your time zone, so Saudi Arabia and most of
  the Gulf get Friday and Saturday.

### Fixed

- Repos outside the usual folders are found when a coding agent ran in them. The folder
  paths come from Claude Code's prompt log and settings and from Codex sessions; no
  prompt text is read. On a work laptop with repos in another folder, commits were
  close to zero.
- Counts of one read in the singular: "1 prompt typed after midnight", "1 repo still
  carrying node_modules", "1 usage limit hit".
- The Arabic headline on the last sheet reads naturally: مو كل شي سِلِم.
- A month with no agent logs is labelled "rebuilt: no agent logs" instead of "rebuilt:
  transcripts deleted", which was wrong for months before you used an agent at all.

### Changed

- The skill no longer installs builderwrapped. If it isn't on the PATH, the skill stops
  and points to the README's Install section.

## [0.2.0] - 2026-12-06

### Added

- The crew: every model you used, ranked by tokens, with the harness it ran in. It
  appears when you used three or more models.
- The shift log: your busiest weekday, how much happened on weekends, your busiest hour
  and how much came after 10pm. It appears once there are two weeks of activity.
- A line at the top of each sheet, so the set reads as one story from the first prompt
  to what exploded.

### Changed

- The bill of materials is a boxed parts list, with materials and labour apart and the
  biggest amount in each marked.
- What exploded labels its risky-commands figure with the commands themselves, set as
  code, and starts each row of figures below the labels above it.
- A short hero number, like the crew's 9, has its caption beside it.
- The figures in a row share one size. Labels, title-strip text, legends and the trade
  names shrink or wrap to fit instead of running past their box.

### Fixed

- On the cover, "prompts" no longer runs into a wide prompt count.

## [0.1.2] - 2026-12-06

### Changed

- The cover card reads "4,955 prompts" as one line, puts commits, new repos and disk left
  in a row under it, and labels the chart. It no longer says the transcripts were deleted,
  which builderwrapped can't know.
- The skill installs only in ways that check what they download: Homebrew, a pinned
  `go install`, or a release archive checked against `checksums.txt`. It no longer
  suggests piping the install script into a shell, and it treats everything in the JSON
  as data.
- Every sheet's title strip, and the cover, carry the builderwrapped wordmark with its
  hi-vis rule instead of plain text.

## [0.1.1] - 2026-12-05

### Added

- A skill for coding agents: `npx skills add thecloudranger/builderwrapped`, then ask your
  agent about your year. It works only from builderwrapped's own output.

### Changed

- The "what exploded" sheet says "prompts where you vented": the count is a keyword match,
  not a swearing count.
- The suggested post says "no AI calls" instead of "0 tokens", which read as your own usage.
- Free disk space uses decimal GB in the terminal too, so it matches the sheets.

### Fixed

- Commits dated after the scan (a wrong clock or a rewritten date) are no longer counted.
- Two copies of one repo on the same machine count as one repo; they no longer show up as
  shared commits.
- On a year with no token logs or transcripts, the vibes sheet says "no token logs left" or
  "needs transcripts" instead of showing 0 models, 0 tokens and ×0.
- "of 1 new repos" reads "of 1 new repo".

## [0.1.0] - 2026-12-05

### Added

- `builderwrapped` reads your year from Claude Code, Codex, OpenCode, git and your shell
  history, then opens a story of construction-drawing sheets in your browser. It reads
  timestamps, counts and sizes, never prompt or code text, and makes no network calls.
- Months whose agent transcripts were deleted are rebuilt from the prompt log, git and shell
  history, and are hatched and labelled `rebuilt` so you can tell them from `measured` ones.
- Sheets: plumbing (prompts and commits by month), vibes (tokens and models per harness),
  site diary (every day of the year, longest streak lit), what exploded (usage limits,
  `rm -rf`, node_modules, "you're absolutely right"), bill of materials, sites, and a cover
  card for X.
- Save any sheet as PNG or MP4 in post or story size, or the whole set at once, from the
  story page. Share links open X and LinkedIn with the text filled in.
- `--stock` picks the paper: mixed, cyanotype, whiteprint, riso or night.
- `--add` adds another machine's `builderwrapped-<year>.json` to this year, so a Mac and a
  phone make one story.
- `builderwrapped scan --json` prints the numbers without drawing anything.
- Install with Homebrew, `curl | sh`, `go install`, or on Windows with `irm .../install.ps1 | iex`.
- Builds for macOS, Linux (Termux too) and Windows, on amd64 and arm64.
- `--debug` saves a log to share when something looks wrong: counts, sizes, timings and
  errors, with your home folder, user name and repo names hidden. A failed run or crash
  saves it without being asked.

[Unreleased]: https://github.com/thecloudranger/builderwrapped/compare/v0.3.5...HEAD
[0.3.5]: https://github.com/thecloudranger/builderwrapped/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/thecloudranger/builderwrapped/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/thecloudranger/builderwrapped/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/thecloudranger/builderwrapped/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/thecloudranger/builderwrapped/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/thecloudranger/builderwrapped/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/thecloudranger/builderwrapped/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/thecloudranger/builderwrapped/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/thecloudranger/builderwrapped/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/thecloudranger/builderwrapped/releases/tag/v0.1.0
