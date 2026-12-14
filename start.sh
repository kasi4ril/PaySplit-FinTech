#!/usr/bin/env bash
set -u

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_PID=""
WEB_PID=""

cleanup() {
  trap - INT TERM
  echo ""
  echo "Stopping PaySplit backend and frontend..."
  [[ -n "$API_PID" ]] && kill "$API_PID" 2>/dev/null || true
  [[ -n "$WEB_PID" ]] && kill "$WEB_PID" 2>/dev/null || true
  wait 2>/dev/null || true
}
trap cleanup INT TERM

echo "Starting Go API on http://localhost:8081 ..."
(
  cd "$ROOT_DIR/backend" || exit 1
  exec env PORT=8081 go run ./cmd/api
) &
API_PID=$!

echo "Starting React frontend on http://localhost:5173 ..."
(
  cd "$ROOT_DIR/frontend" || exit 1
  exec npm run dev
) &
WEB_PID=$!

wait "$API_PID" "$WEB_PID" 2>/dev/null || true
