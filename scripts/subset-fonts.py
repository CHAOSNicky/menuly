#!/usr/bin/env python3
"""Make the small fonts of the menu designs (QR-4): Devanagari, and the handwriting fonts' space.

The published file holds every Devanagari sign, Vedic and Marathi ones included. This
writes one file per weight with the signs Hindi is written in and every joined form of
them, so Hindi looks the same, and a CSS file that loads the published file only when
another sign is on the page. A handwriting font comes first in its text, so its space stands
between Kannada, Hindi and Tamil words too: in a file of its own, the space and the line's
height stay the same and the whole font is not loaded for them. Run it after an update of
@fontsource/noto-sans-devanagari, caveat or great-vibes:

    pip install fonttools==4.69.1 brotli==1.2.0
    python3 scripts/subset-fonts.py
"""
import re
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont

ROOT = Path(__file__).resolve().parent.parent / "packages/menu-render"
PUBLISHED = ROOT / "node_modules/@fontsource"
OUT = ROOT / "src/fonts"

# Signs of other languages and of old texts.
NOT_HINDI = {0x900, 0x904, 0x90E, 0x912, 0x929, 0x931, 0x934, 0x93A, 0x93B, 0x944, 0x946, 0x94A, 0x94E, 0x94F,
             *range(0x951, 0x958), *range(0x960, 0x964)}
HINDI = (set(range(0x900, 0x970)) - NOT_HINDI) | {0x0D, 0x20, 0xA0, 0x200B, 0x200C, 0x200D, 0x20B9, 0x25CC}


def published_signs(css):
    """The signs the published CSS file loads its font for."""
    ranges = re.search(r"unicode-range: ([^;]+);", (PUBLISHED / css).read_text())[1]
    ends = [[int(end, 16) for end in part.strip()[2:].split("-")] for part in ranges.split(",")]
    return {sign for end in ends for sign in range(end[0], end[-1] + 1)}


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


def face(family, weight, url, signs):
    return f"""@font-face {{
  font-family: "{family}";
  font-style: normal;
  font-display: swap;
  font-weight: {weight};
  src: url("{url}") format("woff2");
  unicode-range: {unicode_range(signs)};
}}
"""


def write_subset(published, signs, name):
    font = TTFont(PUBLISHED / published, recalcTimestamp=False)
    options = subset.Options()
    options.flavor = "woff2"
    options.name_IDs = [0, 1, 2, 13, 14]  # the copyright and licence stay in the file
    subsetter = subset.Subsetter(options)
    subsetter.populate(unicodes=signs)
    subsetter.subset(font)
    font.flavor = "woff2"
    font.save(OUT / f"{name}.woff2")


for weight in (400, 700):
    published = f"noto-sans-devanagari/files/noto-sans-devanagari-devanagari-{weight}-normal.woff2"
    write_subset(published, HINDI, f"devanagari-hindi-{weight}")
    css = face("Noto Sans Devanagari", weight, f"./devanagari-hindi-{weight}.woff2", HINDI) + "\n" + face(
        "Noto Sans Devanagari", weight, f"@fontsource/{published}", published_signs(f"noto-sans-devanagari/devanagari-{weight}.css") - HINDI)
    (OUT / f"devanagari-{weight}.css").write_text(
        "/* Written by scripts/subset-fonts.py: the signs of Hindi, and the published file for the rest. */\n" + css)

for family, name, weight in (("Caveat", "caveat", 600), ("Great Vibes", "great-vibes", 400)):
    published = f"{name}/files/{name}-latin-{weight}-normal.woff2"
    # With a full stop, which no page asks this file for: browsers refuse a font that draws nothing.
    write_subset(published, {0x20, 0x2E}, f"{name}-space-{weight}")
    css = face(family, weight, f"./{name}-space-{weight}.woff2", {0x20}) + "\n" + face(
        family, weight, f"@fontsource/{published}", published_signs(f"{name}/latin-{weight}.css") - {0x20})
    (OUT / f"{name}-{weight}.css").write_text(
        "/* Written by scripts/subset-fonts.py: the space, and the published file for the rest. */\n" + css)
