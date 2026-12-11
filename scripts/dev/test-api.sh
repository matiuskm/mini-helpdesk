#!/usr/bin/env bash
# Jalankan tes Go (api) di container dengan Postgres sementara. Aman untuk server RAM 4 GB:
# satu job berat sekaligus (flock), batas memori, GOMAXPROCS=1. Argumen = argumen `go test` (default ./...).
# Contoh: scripts/dev/test-api.sh -run TestF01 ./tests/feature/...
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
exec 9>/tmp/helpdesk-heavy.lock; flock 9
NET=hdtest-$$; PG=hdtest-pg-$$
cleanup(){ docker rm -f "$PG" >/dev/null 2>&1 || true; docker network rm "$NET" >/dev/null 2>&1 || true; }
trap cleanup EXIT
docker network create "$NET" >/dev/null
docker run -d --name "$PG" --network "$NET" --memory 400m --tmpfs /var/lib/postgresql \
  -e POSTGRES_PASSWORD=test -e POSTGRES_HOST_AUTH_METHOD=trust postgres:18.7-alpine >/dev/null
for _ in $(seq 1 40); do docker exec "$PG" pg_isready -U postgres >/dev/null 2>&1 && break; sleep 1; done
docker run --rm --network "$NET" --memory 1500m --memory-swap 1500m \
  -e GOMAXPROCS=1 -e GOGC=50 -e GOFLAGS=-p=1 -e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOPATH=/tmp/gopath \
  -e DATABASE_URL="postgres://postgres:test@$PG:5432/laravel?sslmode=disable" \
  -v "$ROOT/api":/src -v hd_gocache:/tmp/gocache -v hd_gopath:/tmp/gopath -w /src \
  golang:1.27.5-bookworm go test "${@:-./...}"
