#!/usr/bin/env python3
"""Make the small Devanagari fonts of the menu designs (QR-4).

The published file holds every Devanagari sign, Vedic and Marathi ones included. This
writes one file per weight with the signs Hindi is written in and every joined form of
them, so Hindi looks the same, and a CSS file that loads the published file only when
another sign is on the page. Run it after an update of @fontsource/noto-sans-devanagari:

    pip install fonttools==4.69.1 brotli==1.2.0
    python3 scripts/subset-fonts.py
"""
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont

ROOT = Path(__file__).resolve().parent.parent / "packages/menu-render"
PUBLISHED = ROOT / "node_modules/@fontsource/noto-sans-devanagari"
OUT = ROOT / "src/fonts"

# What the published file covers, as its CSS says.
RANGES = [(0x0D, 0x0D), (0x20, 0x20), (0xA0, 0xA0), (0x2BC, 0x2BC), (0x900, 0x97F), (0x1CD0, 0x1CF4), (0x1CF8, 0x1CF9),
          (0x200B, 0x200D), (0x20B9, 0x20B9), (0x20F0, 0x20F0), (0x25CC, 0x25CC), (0xA830, 0xA839),
          (0xA8E0, 0xA8FF), (0x11B00, 0x11B09)]
ALL = {c for first, last in RANGES for c in range(first, last + 1)}
# Signs of other languages and of old texts.
NOT_HINDI = {0x900, 0x904, 0x90E, 0x912, 0x929, 0x931, 0x934, 0x93A, 0x93B, 0x944, 0x946, 0x94A, 0x94E, 0x94F,
             *range(0x951, 0x958), *range(0x960, 0x964)}
HINDI = (set(range(0x900, 0x970)) - NOT_HINDI) | {0x0D, 0x20, 0xA0, 0x200B, 0x200C, 0x200D, 0x20B9, 0x25CC}


def unicode_range(signs):
    parts, signs = [], sorted(signs)
    start = last = signs[0]
    for sign in [*signs[1:], None]:
        if sign == last + 1 if sign is not None else False:
            last = sign
            continue
        parts.append(f"U+{start:X}" if start == last else f"U+{start:X}-{last:X}")
        start = last = sign
    return ", ".join(parts)


def face(weight, url, signs):
    return f"""@font-face {{
  font-family: "Noto Sans Devanagari";
  font-style: normal;
  font-display: swap;
  font-weight: {weight};
  src: url("{url}") format("woff2");
  unicode-range: {unicode_range(signs)};
}}
"""


for weight in (400, 700):
    name = f"noto-sans-devanagari-devanagari-{weight}-normal.woff2"
    font = TTFont(PUBLISHED / "files" / name, recalcTimestamp=False)
    options = subset.Options()
    options.flavor = "woff2"
    options.name_IDs = [0, 1, 2, 13, 14]  # the copyright and licence stay in the file
    subsetter = subset.Subsetter(options)
    subsetter.populate(unicodes=HINDI)
    subsetter.subset(font)
    font.flavor = "woff2"
    font.save(OUT / f"devanagari-hindi-{weight}.woff2")
    css = face(weight, f"./devanagari-hindi-{weight}.woff2", HINDI) + "\n" + face(
        weight, f"@fontsource/noto-sans-devanagari/files/{name}", ALL - HINDI)
    (OUT / f"devanagari-{weight}.css").write_text(
        "/* Written by scripts/subset-fonts.py: the signs of Hindi, and the published file for the rest. */\n" + css)
