set shell := ["bash", "-euo", "pipefail", "-c"]

# List available recipes
[private]
default:
    @just --list

# Build the binary into .tmp/
build:
    go build -o .tmp/grill-tui ./cmd/grill-tui

# Run the worksheet, optionally from a starting number, e.g. `just run 12`
run *args:
    go run ./cmd/grill-tui {{ args }}

# Run the full test suite
test *args:
    go test ./... {{ args }}

# Run the full test suite under the race detector (release gate)
test-race:
    GORACE='atexit_sleep_ms=0' GOFLAGS='-race' just test -count=1 -timeout=20m

# Format all Go sources
fmt:
    go fmt ./...

# Check formatting, run vet, and run the tests
check:
    @unformatted="$(gofmt -l .)"; if [ -n "$unformatted" ]; then echo "needs gofmt:"; echo "$unformatted"; exit 1; fi
    go vet ./...
    go test ./...

# Run `check` without the Go test cache (release gate)
check-uncached:
    GOFLAGS='-count=1 -timeout=180s' just check

# Install grill-tui from this source tree and report where it landed
install:
    go install ./cmd/grill-tui
    @destination="$(go env GOBIN)"; if [ -z "$destination" ]; then destination="$(go env GOPATH)/bin"; fi; echo "installed grill-tui to $destination"

# Install into an isolated GOBIN and exercise the installed command
smoke-install:
    ./scripts/smoke-install.sh

# Recapture the production terminal screenshots into docs/images
screenshots *args:
    ./scripts/capture-screenshots.sh {{ args }}

# Regenerate the README architecture diagram SVGs with Archify
readme-diagrams:
    ./scripts/readme-diagrams.sh

# Remove build artifacts
clean:
    rm -rf .tmp
