"""Subset each locale's script fonts to the characters its locale file uses.

Run from the repo root after editing a locale file:
  .venv/bin/python tools/fonts/locales.py tools/fonts/src internal/render/fonts
"""
import json, os, sys, glob
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer
from fontTools import subset

src, out = sys.argv[1], sys.argv[2]
# Source font and axes for each face a locale names, by its file stem.
SOURCES = {
    "ja-display": ("NotoSansJP[wght].ttf", {"wght": 800}),
    "ja-body-400": ("NotoSansJP[wght].ttf", {"wght": 400}),
    "ja-body-600": ("NotoSansJP[wght].ttf", {"wght": 600}),
    "zh-display": ("NotoSansSC[wght].ttf", {"wght": 800}),
    "zh-body-400": ("NotoSansSC[wght].ttf", {"wght": 400}),
    "zh-body-600": ("NotoSansSC[wght].ttf", {"wght": 600}),
    "ko-display": ("NotoSansKR[wght].ttf", {"wght": 800}),
    "ko-body-400": ("NotoSansKR[wght].ttf", {"wght": 400}),
    "ko-body-600": ("NotoSansKR[wght].ttf", {"wght": 600}),
    "ar-display": ("ReemKufi[wght].ttf", {"wght": 700}),
    "ar-body-400": ("NotoKufiArabic[wght].ttf", {"wght": 400}),
    "ar-body-600": ("NotoKufiArabic[wght].ttf", {"wght": 600}),
}
base = "".join(chr(c) for c in range(0x20, 0x7F)) + "×—–’“”…%·•、。，：；（）「」！？"
for path in sorted(glob.glob("internal/render/locales/*.json")):
    loc = json.load(open(path, encoding="utf-8"))
    if not loc.get("fonts"):
        continue
    text = base + "".join(loc["strings"].values())
    for f in loc["fonts"]:
        stem = f["file"].removesuffix(".woff2")
        name, axes = SOURCES[stem]
        font = TTFont(os.path.join(src, name))
        if axes:
            font = instancer.instantiateVariableFont(font, axes)
        opts = subset.Options(); opts.flavor = "woff2"; opts.layout_features = ["*"]
        opts.name_IDs = ["*"]; opts.notdef_outline = True
        s = subset.Subsetter(opts); s.populate(text=text); s.subset(font)
        dest = os.path.join(out, f["file"]); font.flavor = "woff2"; font.save(dest)
        print(f["file"], os.path.getsize(dest))
