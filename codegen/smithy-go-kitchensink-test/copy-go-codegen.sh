#!/usr/bin/env bash
# Copies a generated Go client into a checked-in module directory.
#
# Only files codegen owns are replaced: the ones listed in the previous run's
# generated.json. Everything else stays, including hand-written tests,
# testdata/ and files the release tooling maintains (go_module_metadata.go).
#
# An existing go.mod is kept, because the release tooling updates its require
# versions; only its go directive is synced with the generated one. The
# module's go.mod gets a replace directive so it builds against this checkout
# of smithy-go, not a release.
#
# Usage: copy-go-codegen.sh <generated-dir> <dest-dir> <smithy-go-root-relative-to-dest>

set -euo pipefail

src=$1
dst=$2
smithy_go_root=$3

if ! command -v go > /dev/null 2>&1; then
    echo "go is not on PATH: the kitchen sink step of the codegen build needs Go to update internal/kitchensinktest" >&2
    exit 1
fi

if [ ! -f "$src/go.mod" ]; then
    echo "no generated go.mod in $src" >&2
    exit 1
fi

mkdir -p "$dst"

# Remove the files the previous run generated, so files codegen no longer
# emits don't linger.
if [ -f "$dst/generated.json" ]; then
    python3 -c '
import json, sys
for f in json.load(open(sys.argv[1]))["files"]:
    if f != "go.mod":
        print(f)
' "$dst/generated.json" | while read -r f; do
        rm -f "$dst/$f"
    done
    find "$dst" -mindepth 1 -type d -empty -delete
fi

# Copy the new output, except go.mod when the module already has one.
(cd "$src" && find . -type f ! -path ./go.mod) | while read -r f; do
    mkdir -p "$dst/$(dirname "$f")"
    cp "$src/$f" "$dst/$f"
done
if [ -f "$dst/go.mod" ]; then
    go_directive=$(cd "$src" && go mod edit -json | python3 -c 'import json, sys; print(json.load(sys.stdin)["Go"])')
    (cd "$dst" && go mod edit -go="$go_directive")
else
    cp "$src/go.mod" "$dst/go.mod"
fi

# Build against the smithy-go checkout this module lives in.
(cd "$dst" && go mod edit -replace "github.com/aws/smithy-go=$smithy_go_root" && go mod tidy)

gofmt -w "$dst"
