#!/usr/bin/env bash
# Recapture production terminal screenshots at 80x24 and 120x36.
# Usage: scripts/capture-screenshots.sh [OUTPUT_DIR]   (default: docs/images)
# Needs Python 3 and DejaVu Sans Mono; pass FONT=/path/to/DejaVuSansMono.ttf
# when the font lives outside the default search paths.

set -euo pipefail

output="${1:-docs/images}"
venv=".tmp/screenshots-venv"

if [ ! -x "$venv/bin/python" ]; then
    python3 -m venv "$venv"
fi
"$venv/bin/pip" install --quiet --disable-pip-version-check -r scripts/screenshot-requirements.txt

just build
mkdir -p "$output"
revision="$(git rev-parse HEAD)"
font_args=()
if [ -n "${FONT:-}" ]; then
    font_args=(--font "$FONT")
fi
for size in 80x24 120x36; do
    "$venv/bin/python" scripts/capture-terminal.py .tmp/grill-tui "$output" \
        --columns "${size%x*}" --rows "${size#*x}" --source-revision "$revision" "${font_args[@]}"
done
