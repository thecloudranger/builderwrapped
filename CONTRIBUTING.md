# Contributing

Thanks for wanting to help. builderwrapped is small, so issues and pull requests both get read.

## Reporting a bug

Run `builderwrapped --debug`. It saves `builderwrapped-debug-<time>.log` next to the story and prints the path. A crash saves the log even without the flag.

The log holds counts, file sizes, timings and errors. Your home folder shows as `~`, your user name as `<user>` and repo folders as short hashes. Read it before you attach it to an [issue](https://github.com/thecloudranger/builderwrapped/issues), then say what you expected and what you got. If a number looks wrong, tell me which harness and shell you use.

## Two rules for code

1. **Never read prompt or code text.** The scanners read timestamps, counts and sizes. Tallies such as "You're absolutely right" count matches and keep no text. A change that needs the text of a prompt, a reply or a file won't go in.
2. **No network calls.** The CLI works offline and the README badge says so. Fonts and icons are embedded.

New dependencies need a good reason. Drawing the cards uses only the Go standard library.

## Working on it

You need Go 1.27 or later.

```sh
go test ./...                          # everything
go test ./internal/render -update      # rewrite the golden SVGs after a deliberate card change
go run ./tools/demo                    # redraw the demo year in site/demo
go run . --no-open --out /tmp/bw       # run it on your own machine
```

The golden test compares every sheet byte for byte. If you change a card, run it with `-update`, then open the changed SVGs in a browser and look at them before you commit. Most layout bugs are only visible that way.

To see a sheet as it looks once its animation has finished, add `style="--t:9s;--play:paused"` to the root `<svg>` element.

## Adding a language

The cards come in English, Arabic, Japanese, Korean and Simplified Chinese (`--lang ar`). Every word on them comes from one file per language in `internal/render/locales/`, so a new language is mostly one file. Russian, Hindi, Hinglish, Malay or anything else is welcome.

1. Copy `en.json` to `<code>.json` and translate the `strings`. Write the way builders in that language post about their work: if people say "commit" or "prompt" in English, keep it. Leave every `%s` and `%d` in place, in the order the sentence needs (`%[2]d` picks the second value).
2. Plural keys ending in `.one` are optional for languages without a singular form.
3. If the script isn't Latin, add its fonts. Pick an OFL font from [google/fonts](https://github.com/google/fonts), put the full font in `tools/fonts/src/`, add its faces to `SOURCES` in `tools/fonts/locales.py`, list them under `fonts` in your file, and run the script (see [tools/fonts/README.md](tools/fonts/README.md)). It cuts each font down to the characters your file uses. Right-to-left languages also get a table of letter widths, so the cards can measure text.
4. Draw the demo year in your language and look at every card:

   ```sh
   go run ./tools/demo /tmp/bw-<code> <code>
   ```

   Long words are where layouts break: the diary headline, the facts row, the title strip and the trade names on What exploded. Shorten the wording before asking for a layout change.
5. `go test ./internal/render` checks that your file has every English key, the same placeholders, and fonts that exist, and that every card draws.

In the pull request, attach a screenshot of every card, and say whether you're a native speaker.

## Pull requests

- One change per pull request, with a test when the change has logic in it.
- For a change to a card, attach before and after screenshots of the card.
- Run `gofmt` and `go vet ./...`. CI runs the tests on macOS, Linux and Windows.

Every pull request gets a preview of the site at its own address, posted on the pull request.
