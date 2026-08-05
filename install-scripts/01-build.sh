#!/usr/bin/env bash
# Build the omp-native fork binary to the shadow install path.
# Safe to re-run after every commit: overwrites ~/.cc-connect/bin/cc-connect.
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_DIR="${HOME}/.cc-connect/bin"
OUT="${BIN_DIR}/cc-connect"
VERSION="v1.5.0-beta.2-omp-native"

cd "$REPO_DIR"
[ -d .git ] || { echo "error: not a git checkout: ${REPO_DIR}" >&2; exit 1; }

COMMIT="$(git rev-parse --short HEAD)"
BUILD_TIME="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"

mkdir -p "$BIN_DIR"
go build -tags no_web \
  -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" \
  -o "$OUT" ./cmd/cc-connect

echo "built: ${OUT} (${VERSION} @ ${COMMIT})"
