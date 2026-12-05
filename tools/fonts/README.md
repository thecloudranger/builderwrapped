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
