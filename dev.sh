#!/bin/bash
set -e
ROOT="$(cd "$(dirname "$0")" && pwd)"

# Load .env if exists
if [ -f "$ROOT/.env" ]; then
  set -a; source "$ROOT/.env"; set +a
fi

echo "=== 星河哨兵 · 本地开发启动 ==="

# Clean up stale processes
fuser -k 8082/tcp 2>/dev/null || true
fuser -k 8083/tcp 2>/dev/null || true
fuser -k 3000/tcp 2>/dev/null || true
sleep 1

# Database fallback: default to existing postgres container
DB_URL="${DATABASE_URL:-postgres://hydra:hydra_secret@localhost:5432/sentinel?sslmode=disable}"

echo "→ Platform  :${PLATFORM_PORT:-8082}  DB=$(echo $DB_URL | cut -d@ -f2 | cut -d/ -f1)"
cd "$ROOT/platform"
PLATFORM_PORT=${PLATFORM_PORT:-8082} DATABASE_URL="$DB_URL" go run ./cmd/server &
PLATFORM_PID=$!

echo "→ AI Engine :8083"
cd "$ROOT/ai-engine" && python3 main.py &
AI_PID=$!

echo "→ Dashboard :3000"
cd "$ROOT/dashboard" && npm run dev &
DASHBOARD_PID=$!

echo ""
echo "=== 全部启动完成 ==="
echo "Dashboard: http://localhost:3000"
echo "Platform:  http://localhost:${PLATFORM_PORT:-8082}/health"
echo "AI Engine: http://localhost:8083/health"

wait
