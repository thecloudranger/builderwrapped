"""Subset each locale's script fonts to the characters its locale file uses.

Run from the repo root after editing a locale file:
  .venv/bin/python tools/fonts/locales.py tools/fonts/src internal/render/fonts
"""
import json, os, sys, glob
import uharfbuzz as hb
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
    "ar-display": ("Tajawal-ExtraBold.ttf", None),
    "ar-body-400": ("Tajawal-Regular.ttf", None),
    "ar-body-600": ("Tajawal-Bold.ttf", None),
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


# Right-to-left scripts join their letters, so a letter's width depends on its
# neighbours. For each one, write the width of its four forms (alone, first,
# middle, last) in ems, shaped with HarfBuzz; the renderer adds them up to place
# and fit Arabic text. "display" is the headline face, "body" the bold body face.
ZWJ = "\u200d"
def shaper(path):
    blob = hb.Blob.from_file_path(path); face = hb.Face(blob); font = hb.Font(face)
    def width(text):
        buf = hb.Buffer(); buf.add_str(text); buf.guess_segment_properties()
        hb.shape(font, buf, {})
        return sum(p.x_advance for p in buf.glyph_positions) / face.upem
    return width
for path in sorted(glob.glob("internal/render/locales/*.json")):
    loc = json.load(open(path, encoding="utf-8"))
    if loc.get("dir") != "rtl":
        continue
    chars = sorted({c for v in loc["strings"].values() for c in v if "\u0600" <= c <= "\u06ff"})
    table = {}
    for role, stem in (("display", "display"), ("body", "body-600")):
        name = SOURCES[loc["code"] + "-" + stem][0]
        w = shaper(os.path.join(src, name)); z = w(ZWJ)
        forms = {c: [round(w(c), 4), round(w(c + ZWJ) - z, 4), round(w(ZWJ + c + ZWJ) - 2 * z, 4), round(w(ZWJ + c) - z, 4)] for c in chars}
        forms["\u0644\u0627"] = [round(w("\u0644\u0627"), 4), 0, 0, round(w(ZWJ + "\u0644\u0627") - z, 4)]
        table[role] = forms
    dest = os.path.join(out, loc["code"] + "-widths.json")
    json.dump(table, open(dest, "w", encoding="utf-8"), ensure_ascii=False, separators=(",", ":"))
    print(dest, os.path.getsize(dest))
