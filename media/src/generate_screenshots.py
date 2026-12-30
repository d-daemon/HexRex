#!/usr/bin/env python3
"""Generate the README screenshots: media/browse-dark.png, media/browse-light.png,
and media/editor.png.

    python3 media/src/generate_screenshots.py

HexRex draws the screens itself, with the real theme catalog and sample
favorites. screens_test.go.txt says which ones. This script draws each screen in
the colors of the theme it shows, as Rex would, and puts a window frame around
it. It doesn't use Rex, its config, or your HexRex files.

Needs Go, rsvg-convert (brew install librsvg), and the JetBrains Mono font.
"""

import json
import os
import re
import subprocess
import tempfile
from html import escape
from pathlib import Path

SRC = Path(__file__).resolve().parent
REPO = SRC.parents[1]
MEDIA = REPO / "media"

FONT = "JetBrainsMonoNL Nerd Font Mono, JetBrains Mono NL, JetBrains Mono, monospace"
FONT_SIZE = 16
CELL_W, CELL_H = 9.6, 21
PADDING, BAR = 18, 36
LIGHTS = ("#FF5555", "#F1FA8C", "#50FA7B")
SCALE = 2  # for high-resolution displays

# Which way each line character goes from the middle of its cell.
LINES = {"─": "lr", "│": "ud", "┌": "rd", "┐": "ld", "└": "ru", "┘": "lu",
         "┬": "lrd", "┴": "lru", "├": "rud", "┤": "lud", "┼": "lrud"}


def capture(folder):
    """Let HexRex write its screens to the folder, as JSON."""
    overlay = folder / "overlay.json"
    test = REPO / "internal/ui/screens_test.go"  # Go sees it here; nothing is written
    overlay.write_text(json.dumps({"Replace": {str(test): str(SRC / "screens_test.go.txt")}}))
    env = {**os.environ, "HEXREX_SCREENS": str(folder)}
    env.pop("GOROOT", None)
    subprocess.run(["go", "test", "-count=1", f"-overlay={overlay}", "-run", "^TestScreens$", "./internal/ui"],
                   cwd=REPO, env=env, check=True)
    overlay.unlink()


def mix(a, b, amount):
    channels = ((int(a[i:i + 2], 16), int(b[i:i + 2], 16)) for i in (1, 3, 5))
    return "#" + "".join(f"{round(x * (1 - amount) + y * amount):02x}" for x, y in channels)


class Style:
    """The colors that the escape codes so far ask for."""

    def __init__(self, theme):
        self.theme = theme
        self.reset()

    def reset(self):
        self.fg = self.bg = None
        self.bold = self.reverse = False

    def apply(self, codes):
        ansi, codes = self.theme["ansi"], [int(c or 0) for c in codes.split(";")]
        while codes:
            c = codes.pop(0)
            if c == 0:
                self.reset()
            elif c == 1:
                self.bold = True
            elif c == 7:
                self.reverse = True
            elif 30 <= c <= 37:
                self.fg = ansi[c - 30]
            elif c == 48 and codes[:1] == [2]:
                self.bg = "#{:02x}{:02x}{:02x}".format(*codes[1:4])
                del codes[:4]
            else:
                raise ValueError(f"HexRex used a code that this script doesn't know: {c}")

    def colors(self):
        """The text color, and the background color or None."""
        if self.reverse:
            return self.bg or self.theme["background"], self.fg or self.theme["foreground"]
        return self.fg or self.theme["foreground"], self.bg


def draw_line(ch, x, y, color):
    cx, cy = x + CELL_W / 2, y + CELL_H / 2
    ends = {"l": (x, cy), "r": (x + CELL_W, cy), "u": (cx, y), "d": (cx, y + CELL_H)}
    path = "".join(f"M{cx:.2f} {cy:.2f}L{ends[way][0]:.2f} {ends[way][1]:.2f}" for way in LINES[ch])
    return f'<path d="{path}" stroke="{color}" stroke-width="1.2" stroke-linecap="square"/>'


def draw_row(row, y, theme):
    style, x, out = Style(theme), PADDING, []
    for i, part in enumerate(re.split(r"\x1b\[([0-9;]*)m", row)):
        if i % 2:
            style.apply(part)
            continue
        if "\x1b" in part:
            raise ValueError(f"unknown escape sequence in {part!r}")
        color, background = style.colors()
        if background and part:
            # A little wider and taller, so that no seams show between cells.
            out.append(f'<rect x="{x:.2f}" y="{y}" width="{len(part) * CELL_W + .3:.2f}" '
                       f'height="{CELL_H + .3}" fill="{background}"/>')
        weight = ' font-weight="700"' if style.bold else ""
        for ch in part:  # one by one, so that each stays in its cell
            if ch in LINES:
                # A little faded, as thin lines are in a terminal.
                out.append(draw_line(ch, x, y, mix(color, background or theme["background"], .25)))
            elif ch != " ":
                out.append(f'<text x="{x:.2f}" y="{y + 15.5}" fill="{color}"{weight}>{escape(ch)}</text>')
            x += CELL_W
    return "".join(out)


def draw(shot):
    theme, rows = shot["theme"], shot["screen"].split("\n")
    background, foreground = theme["background"], theme["foreground"]
    top = BAR + PADDING - 4
    width, height = shot["width"] * CELL_W + 2 * PADDING, top + len(rows) * CELL_H + PADDING - 2
    bar = mix(background, "#000000", .07 if theme["light"] else .22)
    lights = "".join(f'<circle cx="{22 + i * 20}" cy="{BAR / 2:g}" r="6" fill="{c}"/>' for i, c in enumerate(LIGHTS))
    body = "\n".join(draw_row(row, top + i * CELL_H, theme) for i, row in enumerate(rows))
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{width:g}" height="{height:g}" viewBox="0 0 {width:g} {height:g}" font-family="{FONT}" font-size="{FONT_SIZE}">
<clipPath id="window"><rect width="{width:g}" height="{height:g}" rx="12"/></clipPath>
<g clip-path="url(#window)">
<rect width="{width:g}" height="{height:g}" fill="{background}"/>
<rect width="{width:g}" height="{BAR}" fill="{bar}"/>
{lights}
<text x="{width / 2:g}" y="24" text-anchor="middle" font-size="14" fill="{foreground}">hexrex</text>
{body}
</g>
<rect x=".5" y=".5" width="{width - 1:g}" height="{height - 1:g}" rx="11.5" fill="none" stroke="{mix(background, foreground, .25)}"/>
</svg>
"""


def main():
    with tempfile.TemporaryDirectory() as tmp:
        folder = Path(tmp)
        capture(folder)
        for shot in sorted(folder.glob("*.json")):
            svg, png = shot.with_suffix(".svg"), MEDIA / f"{shot.stem}.png"
            svg.write_text(draw(json.loads(shot.read_text(encoding="utf-8"))), encoding="utf-8")
            subprocess.run(["rsvg-convert", "--zoom", str(SCALE), "--output", str(png), str(svg)], check=True)
            print(f"wrote {png}")


if __name__ == "__main__":
    main()
