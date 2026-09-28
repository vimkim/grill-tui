"""Capture a live production grill-tui PTY and rasterize its terminal cells.

Dependencies: pyte 0.8.2 and Pillow 12.3.0. Interface content comes from
actual terminal output; palette, font, and title strip come from this renderer.
This does not verify physical blink.
pyte API: https://pyte.readthedocs.io/en/latest/api.html
Scrolling controls: https://invisible-island.net/xterm/ctlseqs/ctlseqs.html
"""

import argparse
from datetime import datetime, timezone
import fcntl
import hashlib
import json
import os
from pathlib import Path
import pty
import select
import signal
import struct
import tempfile
import termios
import time

import pyte
from PIL import Image, ImageDraw, ImageFont


class TerminalScreen(pyte.Screen):
    """Add the CSI S/T region scrolling emitted by Bubble Tea's renderer."""

    def scroll_up(self, count=1, *parameters, private=False):
        if not parameters and not private:
            self.scroll_region(count, down=False)

    def scroll_down(self, count=1, *parameters, private=False):
        if not parameters and not private:
            self.scroll_region(count, down=True)

    def scroll_region(self, count, down):
        top, bottom = self.margins or (0, self.lines - 1)
        saved_row = self.cursor.y
        self.cursor.y = top if down else bottom
        for _ in range(min(count or 1, bottom - top + 1)):
            if down:
                self.reverse_index()
            else:
                self.index()
        self.cursor.y = saved_row


class TerminalStream(pyte.ByteStream):
    csi = dict(pyte.ByteStream.csi, S="scroll_up", T="scroll_down")
    events = pyte.ByteStream.events | {"scroll_up", "scroll_down"}


def capture(binary, output, columns, rows, font_path):
    output.mkdir(parents=True, exist_ok=True)
    screen = TerminalScreen(columns, rows)
    stream = TerminalStream(screen)
    raw = bytearray()
    answered = {b"\x1b]11;?": False, b"\x1b]10;?": False}
    cursor_replies = 0
    with tempfile.TemporaryDirectory(prefix="grill-tui-capture-") as work:
        pid, terminal = pty.fork()
        if pid == 0:
            fcntl.ioctl(1, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))
            os.chdir(work)
            environment = dict(os.environ, TERM="xterm-256color", NO_COLOR="",
                               XDG_CONFIG_HOME=str(Path(work) / "config"))
            os.execve(str(binary), [str(binary), "--name", "planning", "12"], environment)
        fcntl.ioctl(terminal, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))

        def pump(duration=0.2):
            nonlocal cursor_replies
            deadline = time.monotonic() + duration
            while time.monotonic() < deadline:
                ready, _, _ = select.select([terminal], [], [], min(0.03, max(0, deadline - time.monotonic())))
                if not ready:
                    continue
                try:
                    data = os.read(terminal, 65536)
                except OSError:
                    return
                raw.extend(data)
                stream.feed(data)
                for query, done in list(answered.items()):
                    if not done and query in raw:
                        rgb = b"0000/0000/0000" if b"11;" in query else b"ffff/ffff/ffff"
                        os.write(terminal, query[:-1] + b"rgb:" + rgb + b"\x1b\\")
                        answered[query] = True
                while cursor_replies < raw.count(b"\x1b[6n"):
                    os.write(terminal, b"\x1b[1;1R")
                    cursor_replies += 1

        def wait_for(text):
            deadline = time.monotonic() + 8
            while time.monotonic() < deadline:
                pump()
                if text in "\n".join(screen.display):
                    return
            raise RuntimeError(f"capture did not show {text!r}:\n" + "\n".join(screen.display))

        def send(keys):
            os.write(terminal, keys)
            pump(0.25)

        def save(label):
            prefix = output / f"{label}-{columns}x{rows}"
            prefix.with_suffix(".ansi").write_bytes(raw)
            prefix.with_suffix(".txt").write_text("\n".join(line.rstrip() for line in screen.display) + "\n")
            render(screen, prefix.with_suffix(".png"), f"grill-tui • {columns}×{rows}", font_path)

        try:
            wait_for("Grill TUI")
            for key in [b"r", b"y", b"n"]:
                send(key)
            send(b"i")
            wait_for("Insert Mode")
            send(b"\x1b[200~Keep the draft while resizing.\nPaste literal paragraphs.\nSave with Esc, then undo with u.\x1b[201~")
            wait_for("Save with Esc")
            send(b"\r")
            send(b"k")
            wait_for("Keep the draft")
            save("worksheet")
            send(b"i")
            wait_for("Insert Mode")
            send(b"\x0aNewlines stay in the saved answer.")
            wait_for("Newlines stay")
            save("insert")
            send(b"\x1b")
            send(b"q")
            deadline = time.monotonic() + 3
            while time.monotonic() < deadline:
                ended, status = os.waitpid(pid, os.WNOHANG)
                if ended:
                    pid = 0
                    if status != 0:
                        raise RuntimeError(f"production process exited with status {os.waitstatus_to_exitcode(status)}")
                    break
                pump(0.1)
            if pid:
                raise RuntimeError("production process did not quit within three seconds")
        finally:
            if pid:
                os.kill(pid, signal.SIGTERM)
                os.waitpid(pid, 0)
            os.close(terminal)


PALETTE = dict(black="#12161d", red="#e06c75", green="#98c379", brown="#e5c07b",
               yellow="#e5c07b", blue="#61afef", magenta="#c678dd", cyan="#56b6c2",
               white="#e4e7ec", brightblack="#6e7681", brightred="#ff7b72",
               brightgreen="#b6e3a3", brightyellow="#f3d37d", brightblue="#79c0ff",
               brightmagenta="#d2a8ff", brightcyan="#a5e2e6", brightwhite="#ffffff")


def color(value, fallback):
    if value == "default":
        return fallback
    if value in PALETTE:
        return PALETTE[value]
    if len(value) == 6 and all(char in "0123456789abcdef" for char in value.lower()):
        return "#" + value
    return fallback


def render(screen, destination, title, font_path):
    font = ImageFont.truetype(str(font_path), 18)
    cell_width, cell_height = 11, 23
    padding, top = 20, 48
    background, foreground = "#12161d", "#e4e7ec"
    image = Image.new("RGB", (screen.columns * cell_width + 2 * padding,
                              screen.lines * cell_height + top + padding), background)
    draw = ImageDraw.Draw(image)
    draw.rectangle((0, 0, image.width, 32), fill="#202632")
    draw.text((padding, 5), title, font=font, fill="#aeb8c7")
    for row in range(screen.lines):
        for column in range(screen.columns):
            cell = screen.buffer[row][column]
            fg, bg = color(cell.fg, foreground), color(cell.bg, background)
            if cell.reverse:
                fg, bg = bg, fg
            x, y = padding + column * cell_width, top + row * cell_height
            if bg != background:
                draw.rectangle((x, y, x + cell_width - 1, y + cell_height - 1), fill=bg)
            if cell.data.strip():
                draw.text((x, y), cell.data, font=font, fill=fg)
    # A static bar represents the actual visible terminal cursor location only.
    if not screen.cursor.hidden:
        x, y = padding + screen.cursor.x * cell_width, top + screen.cursor.y * cell_height
        draw.rectangle((x, y, x + 1, y + cell_height - 2), fill=foreground)
    image.save(destination)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--columns", type=int, default=120)
    parser.add_argument("--rows", type=int, default=36)
    parser.add_argument("--source-revision", required=True,
                        help="Git revision used to build the captured production binary")
    parser.add_argument("--font", type=Path, help="DejaVu Sans Mono font file")
    options = parser.parse_args()
    if options.font is None:
        options.font = next((path for path in (
            Path("/usr/share/fonts/dejavu-sans-mono-fonts/DejaVuSansMono.ttf"),
            Path("/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"),
        ) if path.exists()), None)
    if options.font is None or not options.font.is_file():
        parser.error("install DejaVu Sans Mono or pass --font PATH")
    if options.columns < 80 or options.rows < 24:
        parser.error("this demonstration capture requires at least 80 columns and 24 rows")
    capture(options.binary.resolve(), options.output.resolve(), options.columns, options.rows, options.font)
    (options.output / f"capture-{options.columns}x{options.rows}.json").write_text(json.dumps({
        "captured_at": datetime.now(timezone.utc).isoformat(),
        "source_revision": options.source_revision,
        "binary_sha256": hashlib.sha256(options.binary.read_bytes()).hexdigest(),
        "terminal": "xterm-256color",
        "columns": options.columns, "rows": options.rows,
        "renderer": "pyte 0.8.2 with CSI S/T support + Pillow 12.3.0",
        "sample_worksheet": "planning", "sample_range_start": 12,
        "physical_blink_verified": False,
    }, indent=2) + "\n")
