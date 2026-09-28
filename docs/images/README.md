# Production terminal captures

These images replay the production command's actual PTY output in a terminal
emulator and rasterize the resulting cells. The sample Worksheet is `planning`,
starting at Answer Slot 12. The interface text and geometry come from the
production binary. The dark palette, font, and title strip belong to the capture
renderer.

Each capture has a text transcript, raw ANSI output, and JSON provenance with the
source revision, binary SHA-256, terminal dimensions, and renderer versions. A
static image records one cursor position; it cannot prove physical visibility or
blink in a real terminal. Use the [release checklist](../release-checklist.md) for
those observations.

To refresh from a reviewed source revision on Linux, install Python 3 and DejaVu
Sans Mono, then run from the repository root:

```sh
python3 -m venv .tmp/screenshots-venv
.tmp/screenshots-venv/bin/pip install -r scripts/screenshot-requirements.txt
just build
.tmp/screenshots-venv/bin/python scripts/capture-terminal.py .tmp/grill-tui docs/images \
  --columns 80 --rows 24 --source-revision "$(git rev-parse HEAD)"
.tmp/screenshots-venv/bin/python scripts/capture-terminal.py .tmp/grill-tui docs/images \
  --columns 120 --rows 36 --source-revision "$(git rev-parse HEAD)"
```

Pass `--font /path/to/DejaVuSansMono.ttf` if the font is installed elsewhere.
Python and these rendering packages are optional screenshot tools; the command's
build, test, and installed-binary smoke gates do not depend on them.
