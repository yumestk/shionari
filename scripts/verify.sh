#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

case "$#:${1-}" in
  0:|1:--release) ;;
  *) echo "Usage: scripts/verify.sh [--release]" >&2; exit 2 ;;
esac

tmp=$(mktemp -d "${TMPDIR:-/tmp}/shionari-verify.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
unset SHIONARI_BACKUP_HELPER SHIONARI_BACKUP_ROOT SHIONARI_BACKUP_ZIP
unset SHIONARI_TEST_INTERCHANGE SHIONARI_TEST_SQL_SHA256 SHIONARI_FIXTURES
export SHIONARI_DATA_DIR="$tmp/data"

npm --prefix frontend test
npm --prefix frontend run build
npm --prefix frontend run test:ui
go vet ./...
go test -count=1 ./...

if [ "$#" -eq 1 ]; then
  node scripts/verify-schema.mjs
  go test -race -count=1 ./...
  go build -tags production -o "$tmp/shionari" .
  npm --prefix frontend run test:native
  (
    export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
    go vet ./...
    go build -tags production -ldflags="-H windowsgui" -o "$tmp/shionari.exe" .
  )
  echo "Windows amd64 build passed. Windows runtime remains unverified."
fi
