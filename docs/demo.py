#!/usr/bin/env python3
"""Record docs/demo.gif: the real emailsign, in a pseudo-terminal, as Ada.

One frame per token typed, one per answer of the program. This script only draws
the shell prompt, in the style of Powerlevel10k, and the cursor. Needs Go, ImageMagick and the JetBrainsMono Nerd Font:

    python3 docs/demo.py [directory of the fonts]
"""

import fcntl
import os
import pty
import re
import select
import shutil
import struct
import subprocess
import sys
import tempfile
import termios
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FONTS = Path(sys.argv[1] if len(sys.argv) > 1 else "~/Library/Fonts").expanduser()
COLS, ROWS = 68, 33
CELL_W, CELL_H, SIZE, PAD = 12, 26, 20, 16  # this font is 0.6 em wide

BACKGROUND, TEXT, DIM = "#0d1117", "#e6edf3", "#8b949e"
USER, ON_USER = "#e6e6e6", "#0d1117"
FOLDER, ON_FOLDER = "#1f6feb", "#ffffff"
DOTS, CURSOR = "#484f58", "#b1bac4"
SGR = {"2": DIM, "31": "#ff7b72", "32": "#3fb950", "33": "#d29922", "36": "#39c5cf"}
BRANCH, ON_BRANCH = SGR["32"], "#0d1117"

# What Ada types at each question. Every token is a frame.
SESSION = [
    ("Job title", ["IT", " Consultant"]),
    ("Scope or key skills", ["business", " software", ", AI", " integration", ", product", " ownership"]),
    ("Stack in percent", ["Go 45", ", Python 30", ", Shell 25"]),
    ("Does it look right?", ["y"]),
]
END = "your new signature is ready"

# In hundredths of a second.
TYPING, READING, PREVIEW, LAST = 35, 130, 300, 600


class Screen:
    """The few control codes emailsign uses. A cell is (character, colour, bold)."""

    def __init__(self):
        self.rows, self.x, self.color, self.bold = [[]], 0, TEXT, False

    def feed(self, data):
        for params, final, char in re.findall(r"\x1b\[([\d;]*)([A-Za-z])|([^\x1b])", data):
            row = self.rows[-1]
            if final == "m":
                self.style(params)
            elif final == "K":
                del row[self.x:]
            elif final == "C":
                self.x += int(params or 1)
            elif final:
                sys.exit(f"unknown control code {final!r}")
            elif char == "\r":
                self.x = 0
            elif char == "\n":
                self.rows.append([])
            else:
                row[self.x:self.x + 1] = [(char, self.color, self.bold)]
                self.x += 1

    def style(self, params):
        if params in ("", "0"):
            self.color, self.bold = TEXT, False
        elif params == "1":
            self.bold = True
        elif params.startswith("38;5;"):
            n = int(params[5:]) - 16
            self.color = "#" + "".join(f"{v and 55 + 40 * v:02x}" for v in (n // 36, n // 6 % 6, n % 6))
        else:
            self.color = SGR[params]

    def text(self):
        return "\n".join("".join(cell[0] for cell in row) for row in self.rows)


def prompt(command):
    """Two lines: who, where and on which branch, then the command."""
    bar = [(c, ON_USER, USER, False) for c in " \uf179 ada "] + [("\ue0b4", USER, FOLDER, False)]
    bar += [(c, ON_FOLDER, FOLDER, True) for c in " \uf07c ~/emailsign "] + [("\ue0b4", FOLDER, BRANCH, False)]
    bar += [(c, ON_BRANCH, BRANCH, False) for c in " \uf113 \uf126 main "] + [("\ue0b0", BRANCH, None, False)]
    bar += [("·", DOTS, None, False)] * (COLS - len(bar))
    return [bar, [("❯", SGR["32"], None, True), (" ", TEXT, None, False)] + [(c, SGR["32"], None, False) for c in command]]


def layout(screen, command):
    """Cells to draw: (character, colour, background, bold)."""
    rows = prompt(command)
    for row in screen.rows if screen else []:
        rows.append([(c, color, None, bold) for c, color, bold in row])
    if not rows[-1]:  # the program has ended
        return rows[:-1]
    rows[-1].append(("█", CURSOR, None, False))
    return rows


def draw(rows, path):
    if len(rows) > ROWS or max(map(len, rows)) > COLS:
        sys.exit(f"{len(rows)} rows do not fit, change ROWS or COLS")
    commands = []
    for y, row in enumerate(rows):
        for x, (char, color, back, bold) in enumerate(row):
            left, top = PAD + x * CELL_W, PAD + y * CELL_H
            if char == "█":  # as a rectangle, without seams
                back = color
            if back:
                commands.append(f"fill {back} rectangle {left},{top} {left + CELL_W - 1},{top + CELL_H - 1}")
            if char not in " █":
                font = FONTS / f"JetBrainsMonoNerdFontMono-{'Bold' if bold else 'Regular'}.ttf"
                char = "\uf00c" if char == "✔" else char  # not in this font
                quoted = char.replace("\\", "\\\\").replace("'", "\\'")
                commands.append(f"font '{font}' fill {color} text {left},{top + 20} '{quoted}'")
    size = f"{COLS * CELL_W + 2 * PAD}x{ROWS * CELL_H + 2 * PAD}"
    mvg = path.with_suffix(".mvg")
    mvg.write_text("\n".join(commands), encoding="utf-8")
    subprocess.run(["magick", "-size", size, f"xc:{BACKGROUND}", "-pointsize", str(SIZE), "-draw", f"@{mvg}", str(path)], check=True)


def record(tmp):
    """Run emailsign and return [(rows, duration)]."""
    config, binaries, work = (tmp / name for name in ("config/emailsign", "bin", "work"))
    for directory in (config, binaries, work):
        directory.mkdir(parents=True)
    shutil.copy(ROOT / ".env.example", config / ".env")
    key = re.search(r"^SIG_PGP_KEY=(\w+)", (ROOT / ".env.example").read_text(), re.M)[1]
    gpg = binaries / "gpg"
    gpg.write_text(f"#!/bin/sh\necho 'sec:u:255:22:X:1:::u:::scESC:::'\necho 'fpr:::::::::{key}:'\n")
    gpg.chmod(0o755)
    subprocess.run(["go", "build", "-o", binaries, "./cmd/emailsign"], cwd=ROOT, check=True)
    env = {"PATH": f"{binaries}:{os.environ['PATH']}", "HOME": str(tmp), "XDG_CONFIG_HOME": str(tmp / "config"), "TERM": "xterm-256color"}

    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
    program = subprocess.Popen([binaries / "emailsign"], cwd=work, env=env, stdin=slave, stdout=slave, stderr=slave, start_new_session=True)
    os.close(slave)
    screen, pending, deadline = Screen(), b"", time.monotonic() + 30

    def wait(ready):
        nonlocal pending
        while not ready():
            if time.monotonic() > deadline:
                program.kill()
                sys.exit("emailsign did not answer as expected:\n" + screen.text())
            if select.select([master], [], [], 0.1)[0]:
                pending += os.read(master, 4096)
                whole = re.match(rb"(?:[^\x1b]|\x1b\[[\d;]*[A-Za-z])*", pending)[0]
                try:
                    text = whole.decode()
                except UnicodeDecodeError:  # cut inside a character, the rest is coming
                    continue
                pending = pending[len(whole):]
                screen.feed(text)

    command = "emailsign"
    frames = [(layout(None, ""), READING), (layout(None, command), TYPING * 2)]
    asked = 0
    for question, tokens in SESSION:
        def last_line():
            return screen.text().split("\n")[-1]
        wait(lambda: question in screen.text()[asked:] and last_line() == "› ")
        frames.append((layout(screen, command), PREVIEW if "right" in question else READING))
        typed = ""
        for token in tokens:
            os.write(master, token.encode())
            typed += token
            wait(lambda: last_line() == "› " + typed)
            frames.append((layout(screen, command), TYPING))
        asked = len(screen.text())
        os.write(master, b"\r")
    wait(lambda: END in screen.text() and screen.text().endswith("\n"))
    frames.append((layout(screen, command), LAST))
    if program.wait(10):
        sys.exit("emailsign failed")
    return frames


def main():
    with tempfile.TemporaryDirectory() as name:
        tmp = Path(name)
        frames = record(tmp)
        arguments = []
        for i, (rows, duration) in enumerate(frames):
            path = tmp / f"{i:02}.png"
            draw(rows, path)
            arguments += ["-delay", str(duration), str(path)]
        gif = ROOT / "docs" / "demo.gif"
        subprocess.run(["magick", "-loop", "0", *arguments, "+dither", "-layers", "Optimize", str(gif)], check=True)
        print(f"{gif}: {len(frames)} frames, {gif.stat().st_size // 1024} KB, {len(frames[-1][0])} rows")


main()
