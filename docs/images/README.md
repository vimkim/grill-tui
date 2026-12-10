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
just screenshots
```

The recipe runs `scripts/capture-screenshots.sh`, which creates `.tmp/screenshots-venv`,
installs `scripts/screenshot-requirements.txt`, builds `.tmp/grill-tui`, and captures 80×24
and 120×36 with the current `git rev-parse HEAD` as the source revision. Pass an output
directory, as in `just screenshots /tmp/captures`, to capture somewhere other than `docs/images`.

Set `FONT=/path/to/DejaVuSansMono.ttf` if the font is installed elsewhere.
Python and these rendering packages are optional screenshot tools; the command's
build, test, and installed-binary smoke gates do not depend on them.
