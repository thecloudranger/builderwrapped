# Fonts

`internal/render/fonts/` holds subset WOFF2 files of two OFL fonts from [google/fonts](https://github.com/google/fonts):

- Big Shoulders Display (`ofl/bigshouldersdisplay/BigShouldersDisplay[wght].ttf`): Bold 700 and Black 900
- Instrument Sans (`ofl/instrumentsans/InstrumentSans[wdth,wght].ttf`): Regular 400 and SemiBold 600

Each one is a static instance of the variable font, subset to Latin characters plus a few symbols, about 10 KB apiece. The licenses are next to the fonts.

To rebuild them:

```sh
python3 -m venv .venv && .venv/bin/pip install fonttools brotli
.venv/bin/python tools/fonts/make.py <folder with the two .ttf files> internal/render/fonts
```

## Script fonts for other languages

Locales other than English add the fonts their script needs, after the house fonts in each font stack, so Latin text and numbers stay in Big Shoulders and Instrument Sans:

| Locale | Display (labels, headlines) | Body |
|---|---|---|
| ja | Noto Sans JP 800 | Noto Sans JP 400, 600 |
| zh | Noto Sans SC 800 | Noto Sans SC 400, 600 |
| ko | Noto Sans KR 800 | Noto Sans KR 400, 600 |
| ar | Tajawal 800 | Tajawal 400, 700 |

All OFL, from google/fonts; licenses are next to the subsets. The full fonts go in `tools/fonts/src/` (gitignored). After editing a locale file, rebuild its subsets so new characters are covered (right-to-left locales also get a table of shaped letter widths, which needs `uharfbuzz`):

```sh
.venv/bin/python tools/fonts/locales.py tools/fonts/src internal/render/fonts
```
