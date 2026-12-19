#!/usr/bin/env bash
# Container path without toolchain images: build artefacts locally, then run
# alpine/nginx runtime images with the demo compose file.
set -euo pipefail

if [ -z "${SEED_PASSWORD:-}" ]; then
  echo "SEED_PASSWORD is required" >&2
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FE_DIR="${FE_DIR:-$(cd "$ROOT/../peopleos-fe" && pwd)}"
START=$(date +%s)

cd "$ROOT"
mkdir -p dist
CGO_ENABLED=0 go build -o dist/api ./cmd/api
CGO_ENABLED=0 go build -o dist/migrate ./cmd/migrate
CGO_ENABLED=0 go build -o dist/seed ./cmd/seed
docker build -f Dockerfile.runtime -t peopleos-api:runtime .

cd "$FE_DIR"
if [ ! -d node_modules ]; then
  NODE_ENV=development npm ci --include=dev
fi
NODE_ENV=development npm run build >/dev/null
docker build -f Dockerfile.runtime -t peopleos-web:runtime .

cd "$ROOT"
SEED_PASSWORD="$SEED_PASSWORD" docker compose -f docker-compose.demo.yml up -d
for _ in $(seq 1 60); do
  if curl -fsS http://localhost:8080/readyz >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS http://localhost:8080/readyz >/dev/null
STATUS=$(curl -s -o /dev/null -w "%{http_code}" -H "Content-Type: application/json" \
  -d '{"email":"manager@acme.test","password":"'"$SEED_PASSWORD"'"}' \
  http://localhost:8080/api/v1/auth/login)
ELAPSED=$(( $(date +%s) - START ))
echo "peopleos container demo ready in ${ELAPSED}s at http://localhost:8080 (login ${STATUS})"
echo "stop with: docker compose -f docker-compose.demo.yml down"
