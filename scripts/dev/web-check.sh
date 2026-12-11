#!/usr/bin/env bash
# Typecheck + tes vitest (+ opsional lint/build) untuk web di container node. Antre lewat lock yang sama
# dengan test-api.sh. node_modules disimpan di web/node_modules (di-gitignore), jadi run berikutnya cepat.
# Pemakaian: scripts/dev/web-check.sh            -> npm ci (bila perlu) + typecheck + test
#            scripts/dev/web-check.sh build      -> tambah `npm run build` + scan bundle
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
exec 9>/tmp/helpdesk-heavy.lock; flock 9
CMD='[ -d node_modules/next ] || npm ci --ignore-scripts --no-fund --no-audit; npm run typecheck && npm test'
[ "${1:-}" = "build" ] && CMD="$CMD && npm run build && node scripts/scan-bundle.mjs"
docker run --rm --memory 1500m --memory-swap 1500m -u "$(id -u):$(id -g)" \
  -e HOME=/tmp -e npm_config_cache=/tmp/.npm -e NEXT_TELEMETRY_DISABLED=1 \
  -v "$ROOT/web":/src -v hd_npmcache:/tmp/.npm -w /src node:26.15.0-alpine sh -c "$CMD"
