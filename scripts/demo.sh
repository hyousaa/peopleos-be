#!/usr/bin/env bash
# One-command demonstration environment: Postgres container, Go API, built web
# client behind `vite preview`. No Docker image builds for API or web.
set -euo pipefail

if [ -z "${SEED_PASSWORD:-}" ]; then
  echo "SEED_PASSWORD is required (used to seed demo users)" >&2
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FE_DIR="${FE_DIR:-$(cd "$ROOT/../peopleos-fe" && pwd)}"
ADMIN_DATABASE_URL="${ADMIN_DATABASE_URL:-postgres://peopleos:peopleos_dev@localhost:5432/peopleos?sslmode=disable}"
DATABASE_URL="${DATABASE_URL:-postgres://peopleos_app:peopleos_dev@localhost:5432/peopleos?sslmode=disable}"
API_PORT="${API_PORT:-8080}"
WEB_PORT="${WEB_PORT:-4173}"
BIN_DIR="$(mktemp -d)"
API_PID=""
WEB_PID=""

cleanup() {
  [ -n "$API_PID" ] && kill "$API_PID" 2>/dev/null || true
  [ -n "$WEB_PID" ] && kill "$WEB_PID" 2>/dev/null || true
  rm -rf "$BIN_DIR"
}
trap cleanup EXIT INT TERM

cd "$ROOT"
docker compose up -d db >/dev/null
for _ in $(seq 1 30); do
  if docker compose exec -T db pg_isready -U peopleos >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

export DATABASE_URL
go build -o "$BIN_DIR/api" ./cmd/api
go build -o "$BIN_DIR/migrate" ./cmd/migrate
go build -o "$BIN_DIR/seed" ./cmd/seed
DATABASE_URL="$ADMIN_DATABASE_URL" "$BIN_DIR/migrate" up
DATABASE_URL="$ADMIN_DATABASE_URL" "$BIN_DIR/seed"

APP_ENV=demo COOKIE_SECURE=false RATE_BURST=120 HTTP_ADDR=":$API_PORT" "$BIN_DIR/api" >"$BIN_DIR/api.log" 2>&1 &
API_PID=$!
for _ in $(seq 1 30); do
  if curl -fsS "http://localhost:$API_PORT/readyz" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS "http://localhost:$API_PORT/readyz" >/dev/null

if [ -d "$FE_DIR" ]; then
  cd "$FE_DIR"
  if [ ! -d node_modules ]; then
    NODE_ENV=development npm ci --include=dev
  fi
  NODE_ENV=development npm run build >/dev/null
  npx vite preview --port "$WEB_PORT" --strictPort >"$BIN_DIR/web.log" 2>&1 &
  WEB_PID=$!
  for _ in $(seq 1 30); do
    if curl -fsS "http://localhost:$WEB_PORT/" >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done
fi

echo "PeopleOS demo is running:"
echo "  Web:  http://localhost:$WEB_PORT"
echo "  API:  http://localhost:$API_PORT"
echo "  Users: admin@acme.test, manager@acme.test, employee@acme.test (password from SEED_PASSWORD)"
wait "$API_PID" "$WEB_PID"
