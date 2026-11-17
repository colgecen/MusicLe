#!/usr/bin/env python3
"""Regenerate the README screenshots from MusicLe's real TUI renderer.

The Go test hook in screenshot_test.go writes the app's unmodified View()
output as ANSI text at 120x34. This script converts that text to SVG, draws
the macOS-style window frame around it, and writes docs/img/app-home.svg and
docs/img/app-downloads.svg. Run from the repository root:

    python3 scripts/make_screenshots.py
"""

from __future__ import annotations

import os
import re
import subprocess
import sys
import tempfile
import unicodedata
from dataclasses import dataclass, replace
from pathlib import Path
from xml.sax.saxutils import escape

COLUMNS = 120
ROWS = 34
CELL_W = 9.6
CELL_H = 18.0
FONT_SIZE = 15.0
BASELINE = 14.0
PAD = 14.0
TITLEBAR_H = 38.0
RADIUS = 10.0

CONTENT_W = COLUMNS * CELL_W
CONTENT_H = ROWS * CELL_H
WINDOW_W = CONTENT_W + PAD * 2
WINDOW_H = TITLEBAR_H + CONTENT_H + PAD

DEFAULT_FG = "#e6e6e6"
DEFAULT_BG = "#000000"
FONT = "'DejaVu Sans Mono','Liberation Mono','Menlo','Consolas',monospace"

SGR_RE = re.compile(r"\x1b\[([0-9;]*)m")

XTERM16 = [
    "#000000", "#cd3131", "#0dbc79", "#e5e510",
    "#2472c8", "#bc3fbc", "#11a8cd", "#e5e5e5",
    "#666666", "#f14c4c", "#23d18b", "#f5f543",
    "#3b8eea", "#d670d6", "#29b8db", "#ffffff",
]

BOX_CHARS = set("─│┌┐└┘╭╮╯╰├┤┬┴┼")
BLOCK_CHARS = set("▀▁▂▃▄▅▆▇█░")


@dataclass(frozen=True)
class Style:
    fg: str | None = None
    bg: str | None = None
    bold: bool = False
    faint: bool = False
    italic: bool = False
    underline: bool = False
    reverse: bool = False

    def swapped(self) -> "Style":
        if not self.reverse:
            return self
        return replace(self, fg=self.bg or DEFAULT_BG, bg=self.fg or DEFAULT_FG, reverse=False)


@dataclass
class Cell:
    ch: str
    style: Style
    col: int


def xterm256(n: int) -> str:
    if n < 16:
        return XTERM16[n]
    if n < 232:
        n -= 16
        r, g, b = n // 36, (n % 36) // 6, n % 6
        levels = [0, 95, 135, 175, 215, 255]
        return f"#{levels[r]:02x}{levels[g]:02x}{levels[b]:02x}"
    v = 8 + 10 * (n - 232)
    return f"#{v:02x}{v:02x}{v:02x}"


def apply_sgr(style: Style, params: str) -> Style:
    nums = [int(p) if p else 0 for p in params.split(";")] if params else [0]
    i = 0
    while i < len(nums):
        n = nums[i]
        if n == 0:
            style = Style()
        elif n == 1:
            style = replace(style, bold=True)
        elif n == 2:
            style = replace(style, faint=True)
        elif n == 3:
            style = replace(style, italic=True)
        elif n == 4:
            style = replace(style, underline=True)
        elif n == 7:
            style = replace(style, reverse=True)
        elif n in (21, 22):
            style = replace(style, bold=False, faint=False)
        elif n == 23:
            style = replace(style, italic=False)
        elif n == 24:
            style = replace(style, underline=False)
        elif n == 27:
            style = replace(style, reverse=False)
        elif 30 <= n <= 37:
            style = replace(style, fg=XTERM16[n - 30])
        elif 90 <= n <= 97:
            style = replace(style, fg=XTERM16[n - 90 + 8])
        elif 40 <= n <= 47:
            style = replace(style, bg=XTERM16[n - 40])
        elif 100 <= n <= 107:
            style = replace(style, bg=XTERM16[n - 100 + 8])
        elif n == 39:
            style = replace(style, fg=None)
        elif n == 49:
            style = replace(style, bg=None)
        elif n in (38, 48):
            if i + 1 < len(nums) and nums[i + 1] == 5 and i + 2 < len(nums):
                color = xterm256(nums[i + 2])
                i += 2
            elif i + 1 < len(nums) and nums[i + 1] == 2 and i + 4 < len(nums):
                r, g, b = nums[i + 2], nums[i + 3], nums[i + 4]
                color = f"#{r:02x}{g:02x}{b:02x}"
                i += 4
            else:
                color = None
            if color:
                style = replace(style, fg=color) if n == 38 else replace(style, bg=color)
        i += 1
    return style


def parse_line(line: str) -> list[Cell]:
    style = Style()
    cells: list[Cell] = []
    pos = 0
    col = 0
    while pos < len(line):
        m = SGR_RE.search(line, pos)
        if m is None:
            chunk = line[pos:]
            pos = len(line)
        else:
            chunk = line[pos:m.start()]
            pos = m.end()
        for ch in chunk:
            if ch == "\t":
                spaces = 4 - (col % 4)
                for _ in range(spaces):
                    cells.append(Cell(" ", style, col))
                    col += 1
                continue
            width = 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1
            cells.append(Cell(ch, style, col))
            if width == 2:
                cells.append(Cell("", style, col + 1))
            col += width
        if m is not None:
            style = apply_sgr(style, m.group(1))
    return cells


def cells_to_runs(cells: list[Cell]) -> list[list[Cell]]:
    runs: list[list[Cell]] = []
    for cell in cells:
        if runs and runs[-1][-1].style == cell.style:
            runs[-1].append(cell)
        else:
            runs.append([cell])
    return runs


def color_of(style: Style, background: bool) -> str:
    if background:
        return style.bg or DEFAULT_BG
    return style.fg or DEFAULT_FG


def rect(x: float, y: float, w: float, h: float, fill: str, opacity: float | None = None) -> str:
    op = f' fill-opacity="{opacity}"' if opacity is not None else ""
    return f'<rect x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" fill="{fill}"{op}/>'


def draw_text(x: float, y: float, text: str, width: float, style: Style, color: str) -> str:
    if not text.strip():
        return ""
    attrs = [
        f'x="{x:g}"',
        f'y="{y:g}"',
        f'fill="{color}"',
        f'textLength="{width:g}"',
        'lengthAdjust="spacingAndGlyphs"',
        'xml:space="preserve"',
    ]
    if style.bold:
        attrs.append('font-weight="700"')
    if style.faint:
        attrs.append('fill-opacity="0.55"')
    if style.italic:
        attrs.append('font-style="italic"')
    if style.underline:
        attrs.append('text-decoration="underline"')
    return f'<text {" ".join(attrs)}>{escape(text)}</text>'


def draw_box(x: float, y: float, ch: str, color: str) -> str:
    w, h = CELL_W, CELL_H
    cx, cy = x + w / 2, y + h / 2
    stroke = f'stroke="{color}" stroke-width="1.3" fill="none" stroke-linecap="round" stroke-linejoin="round"'
    if ch == "─":
        return f'<line x1="{x:g}" y1="{cy:g}" x2="{x + w:g}" y2="{cy:g}" {stroke}/>'
    if ch == "│":
        return f'<line x1="{cx:g}" y1="{y:g}" x2="{cx:g}" y2="{y + h:g}" {stroke}/>'
    paths = {
        "┌": f'M {cx:g} {y + h:g} L {cx:g} {cy:g} L {x + w:g} {cy:g}',
        "┐": f'M {cx:g} {y + h:g} L {cx:g} {cy:g} L {x:g} {cy:g}',
        "└": f'M {cx:g} {y:g} L {cx:g} {cy:g} L {x + w:g} {cy:g}',
        "┘": f'M {cx:g} {y:g} L {cx:g} {cy:g} L {x:g} {cy:g}',
        "╭": f'M {cx:g} {y + h:g} Q {cx:g} {cy:g} {x + w:g} {cy:g}',
        "╮": f'M {cx:g} {y + h:g} Q {cx:g} {cy:g} {x:g} {cy:g}',
        "╰": f'M {cx:g} {y:g} Q {cx:g} {cy:g} {x + w:g} {cy:g}',
        "╯": f'M {cx:g} {y:g} Q {cx:g} {cy:g} {x:g} {cy:g}',
    }
    if ch in paths:
        return f'<path d="{paths[ch]}" {stroke}/>'
    parts = []
    if ch in "├┤┼":
        parts.append(f'<line x1="{cx:g}" y1="{y:g}" x2="{cx:g}" y2="{y + h:g}" {stroke}/>')
    if ch in "┬┴┼":
        parts.append(f'<line x1="{x:g}" y1="{cy:g}" x2="{x + w:g}" y2="{cy:g}" {stroke}/>')
    if ch == "├":
        parts.append(f'<line x1="{cx:g}" y1="{cy:g}" x2="{x + w:g}" y2="{cy:g}" {stroke}/>')
    if ch == "┤":
        parts.append(f'<line x1="{x:g}" y1="{cy:g}" x2="{cx:g}" y2="{cy:g}" {stroke}/>')
    if ch == "┬":
        parts.append(f'<line x1="{cx:g}" y1="{cy:g}" x2="{cx:g}" y2="{y + h:g}" {stroke}/>')
    if ch == "┴":
        parts.append(f'<line x1="{cx:g}" y1="{y:g}" x2="{cx:g}" y2="{cy:g}" {stroke}/>')
    return "".join(parts)


def draw_block(x: float, y: float, ch: str, color: str) -> str:
    w, h = CELL_W, CELL_H
    if ch == "█":
        return rect(x, y, w, h, color)
    if ch == "▀":
        return rect(x, y, w, h / 2, color)
    if ch == "▄":
        return rect(x, y + h / 2, w, h / 2, color)
    if ch == "░":
        return rect(x, y, w, h, color, 0.18)
    if ch in "▁▂▃▄▅▆▇":
        frac = ("▁▂▃▄▅▆▇").index(ch) + 1
        return rect(x, y + h * (1 - frac / 8), w, h * frac / 8, color)
    return ""


def render_content(lines: list[str]) -> str:
    out: list[str] = []
    for row, raw in enumerate(lines[:ROWS]):
        cells = parse_line(raw)[:COLUMNS]
        if len(cells) < COLUMNS:
            cells += [Cell(" ", Style(), len(cells) + i) for i in range(COLUMNS - len(cells))]
        y = TITLEBAR_H + row * CELL_H
        for run in cells_to_runs(cells):
            st = run[0].style.swapped()
            bg = st.bg
            if bg and bg != DEFAULT_BG:
                x = PAD + run[0].col * CELL_W
                out.append(rect(x, y, len(run) * CELL_W, CELL_H, bg))
            i = 0
            while i < len(run):
                cell = run[i]
                if cell.ch in BOX_CHARS or cell.ch in BLOCK_CHARS:
                    x = PAD + cell.col * CELL_W
                    if cell.ch in BOX_CHARS:
                        out.append(draw_box(x, y, cell.ch, color_of(st, False)))
                    else:
                        out.append(draw_block(x, y, cell.ch, color_of(st, False)))
                    i += 1
                    continue
                j = i
                text = ""
                while j < len(run):
                    c = run[j]
                    if c.ch in BOX_CHARS or c.ch in BLOCK_CHARS:
                        break
                    text += c.ch
                    j += 1
                x = PAD + run[i].col * CELL_W
                out.append(draw_text(x, y + BASELINE, text, (j - i) * CELL_W, st, color_of(st, False)))
                i = j
    return "\n".join(out)


def build_svg(lines: list[str], title: str) -> str:
    body = render_content(lines)
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{WINDOW_W:g}" height="{WINDOW_H:g}" viewBox="0 0 {WINDOW_W:g} {WINDOW_H:g}">
<title>{escape(title)}</title>
<defs>
  <clipPath id="window"><rect x="0" y="0" width="{WINDOW_W:g}" height="{WINDOW_H:g}" rx="{RADIUS:g}"/></clipPath>
</defs>
<g clip-path="url(#window)">
  <rect x="0" y="0" width="{WINDOW_W:g}" height="{WINDOW_H:g}" fill="#1c1c1e"/>
  <rect x="0" y="0" width="{WINDOW_W:g}" height="{TITLEBAR_H:g}" fill="#2b2b2e"/>
  <rect x="{PAD:g}" y="{TITLEBAR_H:g}" width="{CONTENT_W:g}" height="{CONTENT_H:g}" fill="{DEFAULT_BG}"/>
  <g font-family="{FONT}" font-size="{FONT_SIZE:g}" fill="{DEFAULT_FG}">
{body}
  </g>
</g>
<circle cx="26" cy="19" r="6.5" fill="#ff5f57"/>
<circle cx="48" cy="19" r="6.5" fill="#febc2e"/>
<circle cx="70" cy="19" r="6.5" fill="#28c840"/>
<text x="{WINDOW_W / 2:g}" y="24.5" text-anchor="middle" fill="#c8c8cc" font-size="14.5" font-weight="500" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif">{escape(title)}</text>
<rect x="0.5" y="0.5" width="{WINDOW_W - 1:g}" height="{WINDOW_H - 1:g}" rx="{RADIUS:g}" fill="none" stroke="#3a3a3c"/>
</svg>
'''


def trim_lines(text: str) -> list[str]:
    lines = text.split("\n")
    if lines and lines[-1] == "":
        lines.pop()
    return lines


def render_views(out_dir: Path) -> None:
    env = os.environ.copy()
    env["MUSICLE_SCREENSHOT_DIR"] = str(out_dir)
    env.pop("MUSICLE_SCREENSHOT_SIZE", None)
    subprocess.run(
        ["go", "test", "-run", "TestRenderScreenshotViews", "-count=1", "."],
        cwd=Path(__file__).resolve().parent.parent,
        env=env,
        check=True,
    )


def main() -> int:
    root = Path(__file__).resolve().parent.parent
    img_dir = root / "docs" / "img"
    img_dir.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(prefix="musicle-shots-") as tmp:
        tmp_path = Path(tmp)
        render_views(tmp_path)
        for name, title, filename in (
            ("home", "MusicLe", "app-home.svg"),
            ("downloads", "MusicLe Downloads", "app-downloads.svg"),
        ):
            lines = trim_lines((tmp_path / f"{name}.ansi").read_text())
            svg = build_svg(lines, title)
            target = img_dir / filename
            target.write_text(svg)
            print(f"wrote {target.relative_to(root)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
