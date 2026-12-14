#!/usr/bin/env bash
set -e

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

cleanup() {
  echo ""
  echo "Stopping PaySplit backend and frontend..."
  kill 0 2>/dev/null || true
}
trap cleanup INT TERM EXIT

echo "Starting Go API on http://localhost:8081 ..."
(
  cd "$ROOT_DIR/backend"
  PORT=8081 go run ./cmd/api
) &

echo "Starting React frontend on http://localhost:5173 ..."
(
  cd "$ROOT_DIR/frontend"
  npm run dev
) &

wait
