import sys, os
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer
from fontTools import subset
src, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)
# Characters the posters, story and CLI-facing text use: Latin, digits, punctuation, a few symbols.
text = "".join(chr(c) for c in range(0x20, 0x7F)) + "×→←–—’‘“”…·•©°±≈€£¥%"
jobs = [
    ("BigShouldersDisplay.ttf", {"wght": 700}, "BigShouldersDisplay-Bold.woff2"),
    ("BigShouldersDisplay.ttf", {"wght": 900}, "BigShouldersDisplay-Black.woff2"),
    ("InstrumentSans.ttf", {"wght": 400, "wdth": 100}, "InstrumentSans-Regular.woff2"),
    ("InstrumentSans.ttf", {"wght": 600, "wdth": 100}, "InstrumentSans-SemiBold.woff2"),
]
for f, axes, name in jobs:
    font = TTFont(os.path.join(src, f))
    static = instancer.instantiateVariableFont(font, axes)
    opts = subset.Options(); opts.flavor = "woff2"; opts.layout_features = ["kern", "liga", "tnum", "lnum"]
    opts.name_IDs = ["*"]; opts.notdef_outline = True
    s = subset.Subsetter(opts); s.populate(text=text); s.subset(static)
    path = os.path.join(out, name); static.flavor = "woff2"; static.save(path)
    print(name, os.path.getsize(path))
