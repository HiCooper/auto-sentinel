#!/bin/bash
set -e
ROOT="$(cd "$(dirname "$0")" && pwd)"

# Load .env if exists
if [ -f "$ROOT/.env" ]; then
  set -a; source "$ROOT/.env"; set +a
fi

echo "=== 星河哨兵 · 本地开发启动 ==="

# Clean up stale processes
fuser -k 9082/tcp 2>/dev/null || true
fuser -k 9083/tcp 2>/dev/null || true
fuser -k 9001/tcp 2>/dev/null || true
sleep 1

# Use existing postgres container on :5432
DB_URL="${DATABASE_URL:-postgres://hydra:hydra_secret@localhost:5432/sentinel?sslmode=disable}"

echo "→ Platform  :9082  DB=$(echo $DB_URL | cut -d@ -f2 | cut -d/ -f1)"
cd "$ROOT/platform"
PLATFORM_PORT=9082 DATABASE_URL="$DB_URL" go run ./cmd/server &
PLATFORM_PID=$!

echo "→ AI Engine :9083"
cd "$ROOT/ai-engine" && PORT=9083 python3 main.py &
AI_PID=$!

echo "→ Dashboard :9001"
cd "$ROOT/dashboard" && PORT=9001 npm run dev &
DASHBOARD_PID=$!

echo ""
echo "=== 全部启动完成 ==="
echo "Dashboard: http://localhost:9001"
echo "Platform:  http://localhost:9082/health"
echo "AI Engine: http://localhost:9083/health"

wait
