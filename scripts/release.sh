#!/usr/bin/env bash
# Build a verified source zip and six-platform binaries. Binaries stay in dist/
# and are never committed; the source archive excludes .git and dist/.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
VERSION="$(tr -d '[:space:]' < services/mol-core-go/internal/version/VERSION)"

bash verify.sh

mkdir -p dist
ZIP="dist/ra3-molstudio-${VERSION}-source.zip"
rm -f "$ZIP"
zip -qr "$ZIP" . \
  -x '.git/*' \
  -x '_bundle/*' \
  -x 'dist/*' \
  -x '*/node_modules/*' \
  -x 'evidence/coverage.out' \
  -x '*.zip' \
  -x '*.tmp'

SIZE="$(stat -c %s "$ZIP")"
echo "source zip: $ZIP ($SIZE bytes)"
if [ "$SIZE" -gt 30000000 ]; then
  echo "FAIL: source zip exceeds 30 MB" >&2
  exit 1
fi
( cd dist && sha256sum ra3-molstudio-${VERSION}-source.zip molstudio-server-* molstudio-desktop-* > SHA256SUMS )
echo "release artifacts ready in dist/; SHA256SUMS written"
