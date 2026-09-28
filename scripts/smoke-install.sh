#!/usr/bin/env bash

set -euo pipefail

install_directory="$(mktemp -d)"
cleanup() {
    rm -rf "$install_directory"
}
trap cleanup EXIT

GOBIN="$install_directory" just install
GRILL_TUI_TEST_BINARY="$install_directory/grill-tui" \
    just test -run '^TestInstalledWorksheetWorkflow$' -count=1 -timeout=90s
