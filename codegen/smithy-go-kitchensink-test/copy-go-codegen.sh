#!/usr/bin/env bash
# Copies a generated Go client into a checked-in module directory.
#
# Everything in the destination is replaced except hand-written tests
# (*_test.go) and testdata/ directories. The module's go.mod gets a replace
# directive so it builds against this checkout of smithy-go, not a release.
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

# Remove previously generated files, keep hand-written tests and testdata.
find "$dst" -mindepth 1 -type f \
    ! -name '*_test.go' \
    ! -path '*/testdata/*' \
    ! -name 'README.md' \
    -delete
find "$dst" -mindepth 1 -type d -empty -delete

cp -R "$src"/. "$dst"/

# Build against the smithy-go checkout this module lives in.
(cd "$dst" && go mod edit -replace "github.com/aws/smithy-go=$smithy_go_root" && go mod tidy)

gofmt -w "$dst"
