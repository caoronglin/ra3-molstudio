#!/usr/bin/env bash
# One-command reproducibility gate for MolStudio v13.
# Exit code 0 means every enforced gate passed.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [ "${1:-}" = "--repo" ] && [ -n "${2:-}" ]; then
  REPO="$(cd "$2" && pwd)"
fi
if [ -f /root/goenv.sh ]; then
  # Optional local toolchain pin used by this execution environment.
  # shellcheck disable=SC1091
  . /root/goenv.sh
fi

MODULE="$REPO/services/mol-core-go"
EVIDENCE="$REPO/evidence"
mkdir -p "$EVIDENCE"
cd "$REPO"

VERSION="$(tr -d '[:space:]' < "$MODULE/internal/version/VERSION")"
if [ "$VERSION" != "13.0.0" ]; then
  echo "FAIL: expected VERSION 13.0.0, found '$VERSION'" >&2
  exit 1
fi
echo "== MolStudio $VERSION reproducibility verification =="
echo "repo: $REPO"
go version

run_log() {
  local name="$1"; shift
  echo "-- $name"
  "$@" 2>&1 | tee "$EVIDENCE/$name.log"
}

echo "== [1/11] gofmt (must be empty) =="
: > "$EVIDENCE/gofmt.log"
mapfile -t GO_FILES < <(find "$MODULE/cmd" "$MODULE/internal" "$MODULE/testdata" "$REPO/scripts/gen_zmra3_profile" -name '*.go' -type f 2>/dev/null | sort)
if [ "${#GO_FILES[@]}" -gt 0 ]; then
  gofmt -l "${GO_FILES[@]}" | tee "$EVIDENCE/gofmt.log"
fi
if [ -s "$EVIDENCE/gofmt.log" ]; then
  echo "FAIL: gofmt -l is non-empty" >&2
  exit 1
fi

echo "== [2/11] go vet =="
( cd "$MODULE" && go vet ./... ) 2>&1 | tee "$EVIDENCE/go_vet.log"

echo "== [3/11] race tests + coverage =="
(
  cd "$MODULE"
  CGO_ENABLED=1 go test -race -count=1 -coverprofile="$EVIDENCE/coverage.out" ./...
) 2>&1 | tee "$EVIDENCE/go_test_race.log"
( cd "$MODULE" && go tool cover -func="$EVIDENCE/coverage.out" ) > "$EVIDENCE/coverage.txt"
tail -1 "$EVIDENCE/coverage.txt"

echo "== [4/11] per-package coverage thresholds =="
( cd "$MODULE" && go test -count=1 -cover ./internal/apiserver ./internal/decision ./internal/geom ) 2>&1 | tee "$EVIDENCE/coverage_packages.log"
check_pkg() {
  local pkg="$1" min="$2" line pct
  line="$(grep -E "internal/$pkg([[:space:]]|$)" "$EVIDENCE/coverage_packages.log" | tail -1 || true)"
  pct="$(printf '%s\n' "$line" | grep -oE 'coverage: [0-9.]+%' | head -1 | awk '{print $2}' | tr -d '%')"
  if [ -z "$pct" ]; then
    echo "FAIL: could not read coverage for $pkg" >&2
    exit 1
  fi
  awk -v p="$pct" -v m="$min" -v pkg="$pkg" 'BEGIN { if (p+0 < m+0) { printf "FAIL: %s coverage %.1f%% < %.1f%%\n", pkg, p, m; exit 1 } else { printf "PASS: %s coverage %.1f%% >= %.1f%%\n", pkg, p, m } }'
}
check_pkg apiserver 70
check_pkg decision 90
check_pkg geom 95
TOTAL="$(tail -1 "$EVIDENCE/coverage.txt" | grep -oE '[0-9.]+%' | tail -1 | tr -d '%')"
awk -v p="$TOTAL" 'BEGIN { if (p+0 < 80) { printf "FAIL: total coverage %.1f%% < 80%%\n", p; exit 1 } else { printf "PASS: total coverage %.1f%% >= 80%%\n", p } }'

echo "== [5/11] acceptance-focused verbose evidence =="
( cd "$MODULE" && go test -count=1 -v ./internal/geom -run 'TestSuperposeInvariance|TestSuperposeMatchesUSalignFixture' ) 2>&1 | tee "$EVIDENCE/superpose_invariance.log"
cp "$MODULE/testdata/usalign_zmra3_5dxl.txt" "$EVIDENCE/usalign_zmra3_5dxl.txt"
( cd "$MODULE" && go test -count=1 -v ./internal/decision -run 'TestHoldoutDatasetAndReport|TestDecisionVectorsGoAndGeneratedJavaScriptMatch' ) 2>&1 | tee "$EVIDENCE/benchmark_holdout.log"
( cd "$MODULE" && go test -count=1 -v ./internal/auth -run 'TestIDTokenRejectsForgedSignature' ) 2>&1 | tee "$EVIDENCE/oidc_forged_signature.log"
( cd "$MODULE" && go test -count=1 -v ./cmd/server -run 'TestIDTokenForgeryRejectedAtHTTPCallback' ) 2>&1 | tee "$EVIDENCE/oidc_forged_http.log"
( cd "$MODULE" && go test -count=1 -v ./cmd/server -run 'TestGracefulShutdownCompletesInflightRequest' ) 2>&1 | tee "$EVIDENCE/graceful_shutdown.log"
( cd "$MODULE" && go test -count=1 -v ./internal/provenance ) 2>&1 | tee "$EVIDENCE/provenance.log"
( cd "$MODULE" && go test -count=1 -v ./internal/qc -run 'TestRunBioAuditRealZmRA3And5DXL|TestBioAuditAdversarialSyntheticStructures' ) 2>&1 | tee "$EVIDENCE/bio_audit.log"

echo "== [6/11] six zero-CGO platform builds =="
mkdir -p "$REPO/dist"
: > "$EVIDENCE/platform_builds.log"
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    ext=""
    [ "$os" = windows ] && ext=".exe"
    echo "-- $os/$arch" | tee -a "$EVIDENCE/platform_builds.log"
    (
      cd "$MODULE"
      CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -ldflags="-s -w" -o "$REPO/dist/molstudio-server-$os-$arch$ext" ./cmd/server
      CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -ldflags="-s -w" -o "$REPO/dist/molstudio-desktop-$os-$arch$ext" ./cmd/desktop
    ) 2>&1 | tee -a "$EVIDENCE/platform_builds.log"
  done
done
ls -lh "$REPO/dist" | tee -a "$EVIDENCE/platform_builds.log"

echo "== [7/11] frontend single-source idempotence + offline gates =="
( cd "$REPO" && sha256sum docs/index.html services/mol-core-go/cmd/server/web/index.html services/mol-core-go/cmd/desktop/web/index.html > /tmp/molstudio-web-before.sha )
( cd "$REPO" && go run web/build.go ) 2>&1 | tee "$EVIDENCE/web_build.log"
( cd "$REPO" && sha256sum docs/index.html services/mol-core-go/cmd/server/web/index.html services/mol-core-go/cmd/desktop/web/index.html > /tmp/molstudio-web-after.sha )
diff -u /tmp/molstudio-web-before.sha /tmp/molstudio-web-after.sha | tee "$EVIDENCE/web_idempotence.diff"
md5sum docs/index.html services/mol-core-go/cmd/server/web/index.html services/mol-core-go/cmd/desktop/web/index.html | tee -a "$EVIDENCE/web_build.log"
HTTPS_COUNT="$(grep -c 'https://' docs/index.html || true)"
CDN_COUNT="$(grep -cE 'cdn\.tailwindcss\.com|unpkg\.com|cdnjs\.cloudflare\.com' docs/index.html || true)"
echo "https:// occurrences: $HTTPS_COUNT; CDN occurrences: $CDN_COUNT" | tee -a "$EVIDENCE/web_build.log"
[ "$HTTPS_COUNT" -eq 0 ] || { echo "FAIL: literal https:// in docs/index.html" >&2; exit 1; }
[ "$CDN_COUNT" -eq 0 ] || { echo "FAIL: CDN reference in docs/index.html" >&2; exit 1; }
u1="$(md5sum docs/index.html | awk '{print $1}')"
u2="$(md5sum services/mol-core-go/cmd/server/web/index.html | awk '{print $1}')"
u3="$(md5sum services/mol-core-go/cmd/desktop/web/index.html | awk '{print $1}')"
[ "$u1" = "$u2" ] && [ "$u2" = "$u3" ] || { echo "FAIL: frontend outputs differ" >&2; exit 1; }

echo "== [8/11] data generator idempotence =="
DATA_GO="$MODULE/internal/decision/zmra3_data.go"
DATA_MANIFEST="$MODULE/internal/decision/testdata/profile_manifest.json"
sha256sum "$DATA_GO" "$DATA_MANIFEST" "$REPO/web/decision_snapshot.js" "$REPO/web/offline_snapshot.js" "$MODULE/testdata/decision_vectors.json" > /tmp/molstudio-data-before.sha
( cd "$REPO/scripts/gen_zmra3_profile" && go run . -root ../.. ) 2>&1 | tee "$EVIDENCE/data_generator.log"
( cd "$MODULE" && go run ./cmd/genwebassets/main.go -root ../.. ) 2>&1 | tee -a "$EVIDENCE/data_generator.log"
( cd "$MODULE" && go run ./cmd/genwebassets/main.go -root ../.. ) >/dev/null
sha256sum "$DATA_GO" "$DATA_MANIFEST" "$REPO/web/decision_snapshot.js" "$REPO/web/offline_snapshot.js" "$MODULE/testdata/decision_vectors.json" > /tmp/molstudio-data-after.sha
diff -u /tmp/molstudio-data-before.sha /tmp/molstudio-data-after.sha | tee "$EVIDENCE/data_idempotence.diff"

echo "== [9/11] source grep gates =="
if grep -qnF -- "-8.09" docs/index.html web/template.html services/mol-core-go/internal/tooluniverse/registry.go; then
  echo "FAIL: hardcoded -8.09 literal found"; exit 1
fi
if grep -rnE "toast\('[^']*[0-9]+\.[0-9]" "$REPO/web/template.html" "$REPO/docs/index.html"; then
  echo "FAIL: hardcoded numeric toast" >&2
  exit 1
fi
if grep -rnE 'v6\.1|v9\.0|v10\.0|v11\.0|v12\.0' \
  --include='*.go' --include='*.html' --include='*.md' \
  "$MODULE/cmd" "$MODULE/internal" "$REPO/web/template.html" "$REPO/README.md" "$REPO/docs" 2>/dev/null \
  | grep -vE 'CHANGELOG|EVIDENCE|ACCEPTANCE' | tee "$EVIDENCE/old_version_grep.log"; then
  if [ -s "$EVIDENCE/old_version_grep.log" ]; then
    echo "FAIL: old semantic-version literal remains in source/docs" >&2
    exit 1
  fi
fi
for id in alRmsd alTM alGDT drScore drVol mDDG mFold mDec mB62 mGran mConf qcRama qcPep qcScore bpMW bpPI bpGravy; do
  line="$(grep -oE "id=\"$id\"[^>]*>[^<]*<" "$REPO/web/template.html" | head -1 || true)"
  if printf '%s' "$line" | grep -qE '>[^<]*[0-9]'; then
    echo "FAIL: panel $id has a hardcoded numeric initial value: $line" >&2
    exit 1
  fi
done

echo "== [10/11] source size =="
SIZE_BYTES="$(du -sb --exclude=.git --exclude=dist --exclude=evidence --exclude=_bundle "$REPO" | awk '{print $1}')"
echo "source working-tree bytes (excluding .git/dist/evidence): $SIZE_BYTES" | tee "$EVIDENCE/source_size.log"
if [ "$SIZE_BYTES" -gt 30000000 ]; then
  echo "FAIL: source tree exceeds 30 MB" >&2
  exit 1
fi
if git -C "$REPO" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  if git -C "$REPO" ls-files | grep -qE '(^|/)dist_[^/]*/|(^|/)bin/|\.exe$'; then
    echo "FAIL: generated binary/dist path is tracked by git" >&2
    exit 1
  fi
else
  echo "not a git worktree; tracked-binary check skipped for source archive" | tee -a "$EVIDENCE/source_size.log"
fi

echo "== [11/11] summary =="
{
  echo "version=$VERSION"
  echo "totalCoverage=$TOTAL"
  echo "frontendMD5=$u1"
  echo "sourceBytes=$SIZE_BYTES"
  echo "usalign: see usalign_zmra3_5dxl.txt and superpose_invariance.log"
  echo "holdout: see benchmark_holdout.log and benchmark_holdout.json"
  echo "forged-token HTTP: see oidc_forged_http.log"
} | tee "$EVIDENCE/verify_summary.txt"
echo "MAKE VERIFY PASS"
