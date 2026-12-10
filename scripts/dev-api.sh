#!/usr/bin/env bash
# Jalankan perintah Go/Laravel di container toolbox, tersambung ke jaringan compose (DB dev).
# Contoh: scripts/dev-api.sh go test ./...
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; . ./.env; set +a
exec sudo docker run --rm --network helpdesk_default \
  -v "$PWD/api":/work -w /work \
  -v helpdesk-go-cache:/go -e GOPATH=/go -e GOFLAGS=-buildvcs=false \
  -e DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@db:5432/${POSTGRES_DB}?sslmode=disable" \
  -e APP_KEY="${APP_KEY}" \
  --user 1000:1000 -e HOME=/tmp \
  --memory 1200m \
  helpdesk-toolbox:spike "$@"
