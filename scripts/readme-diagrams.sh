#!/usr/bin/env bash
# Regenerate assets/readme/how-it-works-{light,dark}.svg from
# assets/readme/source/how-it-works.json with Archify.
# Set ARCHIFY to the Archify skill directory (default: ~/.claude/skills/archify).
# Update meta.repository.revision in the source JSON to the commit whose
# source ranges the diagram cites before regenerating.

set -euo pipefail

archify="${ARCHIFY:-$HOME/.claude/skills/archify}"
repo_root="$(git rev-parse --show-toplevel)"
source_json="$repo_root/assets/readme/source/how-it-works.json"
light="$repo_root/assets/readme/how-it-works-light.svg"
dark="$repo_root/assets/readme/how-it-works-dark.svg"

if [ ! -f "$archify/bin/archify.mjs" ]; then
    echo "Archify not found at $archify; set ARCHIFY to the skill directory" >&2
    exit 1
fi

work="$(mktemp -d)"
trap 'rm -rf "${work:?}"' EXIT

# finalize writes meta.output (how-it-works.html) relative to its working directory.
(cd "$work" && node "$archify/bin/archify.mjs" finalize architecture "$source_json" how-it-works.html \
    --repo-root "$repo_root" --quality showcase --json >/dev/null)

# export-svg refuses to overwrite, so export to the work directory and move into place.
node "$archify/bin/export-svg.mjs" "$work/how-it-works.html" "$work/light.svg" light
node "$archify/bin/export-svg.mjs" "$work/how-it-works.html" "$work/dark.svg" dark
mv "$work/light.svg" "$light"
mv "$work/dark.svg" "$dark"
echo "wrote $light and $dark"
