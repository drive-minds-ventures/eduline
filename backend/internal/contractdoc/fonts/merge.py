"""Makes EdulineContract.ttf and -Bold.ttf: DejaVu Sans plus Nanum Gothic's Korean, without hinting.

pip install fonttools; python3 merge.py <folder with DejaVuSans*.ttf and NanumGothic*.ttf>
"""

import os
import sys
import tempfile

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.ttLib.scaleUpem import scale_upem
from fontTools.merge import Merger

SRC, OUT, TMP = sys.argv[1] + "/", os.path.dirname(os.path.abspath(__file__)) + "/", tempfile.mkdtemp() + "/"


def sub(src, uni, out):
    o = subset.Options()
    o.hinting = False
    o.layout_features = []
    o.name_IDs = []
    o.notdef_outline = True
    o.glyph_names = False
    o.drop_tables += [
        "GPOS",
        "GSUB",
        "GDEF",
        "kern",
        "FFTM",
        "vhea",
        "vmtx",
        "VORG",
        "BASE",
        "MATH",
        "STAT",
        "meta",
        "bloc",
        "bdat",
        "EBLC",
        "EBDT",
        "EBSC",
        "gasp",
        "prep",
        "fpgm",
        "cvt ",
        "hdmx",
        "LTSH",
        "VDMX",
        "DSIG",
    ]
    f = TTFont(src)
    s = subset.Subsetter(o)
    s.populate(unicodes=uni)
    s.subset(f)
    if f["head"].unitsPerEm != 2048:
        scale_upem(f, 2048)
    f.save(out)


for dv, nm, out, style in (
    ("DejaVuSans", "NanumGothic", "EdulineContract", "Regular"),
    ("DejaVuSans-Bold", "NanumGothicBold", "EdulineContract-Bold", "Bold"),
):
    d = TTFont(SRC + dv + ".ttf")
    have = set(u for u in d.getBestCmap() if u < 0x10000)
    k = set(TTFont(SRC + nm + ".ttf").getBestCmap())
    ko = {u for u in k if 0xAC00 <= u <= 0xD7A3 or 0x3131 <= u <= 0x318E or 0x3000 <= u <= 0x303F} - have
    sub(SRC + dv + ".ttf", have, TMP + "a.ttf")
    sub(SRC + nm + ".ttf", ko, TMP + "b.ttf")
    m = Merger().merge([TMP + "a.ttf", TMP + "b.ttf"])
    for t in ("hhea", "OS/2"):
        for a in ("ascent", "descent", "lineGap", "sTypoAscender", "sTypoDescender", "usWinAscent", "usWinDescent"):
            if hasattr(d[t], a):
                setattr(m[t], a, getattr(d[t], a))
    m["head"].xMin, m["head"].yMin, m["head"].xMax, m["head"].yMax = [
        getattr(d["head"], a) for a in ("xMin", "yMin", "xMax", "yMax")
    ]
    n = m["name"]
    n.names = []
    for i, v in (
        (1, "Eduline Contract"),
        (2, style),
        (4, "Eduline Contract " + style),
        (6, "EdulineContract-" + style),
        (13, "SIL OFL 1.1 (Korean) and the DejaVu licence (the rest); see LICENSE"),
    ):
        n.setName(v, i, 3, 1, 0x409)
    m.save(OUT + out + ".ttf")
    c = set(TTFont(OUT + out + ".ttf").getBestCmap())
    print(out, len(have - c), len(ko), len(ko - c))
