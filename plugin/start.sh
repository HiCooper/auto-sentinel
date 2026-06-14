#!/bin/bash
# Sentinel Log Plugin — 启动脚本
# 用法:
#   ./start.sh
#   SENTINEL_SERVICE_NAME=tracker-admin SENTINEL_URL=http://localhost:9082 bash start.sh

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PID_FILE="$SCRIPT_DIR/sentinel-plugin.pid"

# 环境变量默认值
export SENTINEL_URL="${SENTINEL_URL:-http://localhost:9082}"
export SENTINEL_AUTH_TOKEN="${SENTINEL_AUTH_TOKEN:-sentinel-plugin-secret}"
export SENTINEL_SERVICE_NAME="${SENTINEL_SERVICE_NAME:?请设置 SENTINEL_SERVICE_NAME 环境变量}"
export SENTINEL_LOG_BASE_PATH="${SENTINEL_LOG_BASE_PATH:-}"
export SENTINEL_POLL_INTERVAL="${SENTINEL_POLL_INTERVAL:-10}"
export SENTINEL_FLUSH_INTERVAL="${SENTINEL_FLUSH_INTERVAL:-5}"
export SENTINEL_BATCH_SIZE="${SENTINEL_BATCH_SIZE:-10}"

# 停止已有实例
if [ -f "$PID_FILE" ]; then
    OLD_PID=$(cat "$PID_FILE")
    if kill -0 "$OLD_PID" 2>/dev/null; then
        echo "Stopping existing plugin (PID $OLD_PID)..."
        kill "$OLD_PID"
        sleep 1
    fi
    rm -f "$PID_FILE"
fi

# 启动插件
cd "$SCRIPT_DIR"
nohup python3 sentinel-plugin.py >> "$SCRIPT_DIR/sentinel-plugin.log" 2>&1 &
PID=$!
echo "$PID" > "$PID_FILE"

echo "=== Sentinel Log Plugin ==="
echo "Service:  $SENTINEL_SERVICE_NAME"
echo "Server:   $SENTINEL_URL"
echo "PID:      $PID"
echo "Log:      $SCRIPT_DIR/sentinel-plugin.log"
echo ""
echo "停止: kill $PID"
