#!/usr/bin/env python3
"""
Sentinel Log Plugin — 日志采集上报插件
=======================================
独立运行的后台进程，定时从 Sentinel 服务端拉取配置，根据配置监听日志文件，
将原始日志行批量上报到 Sentinel 平台。

用法:
  SENTINEL_URL=http://localhost:9082 \
  SENTINEL_AUTH_TOKEN=sentinel-plugin-secret \
  SENTINEL_SERVICE_NAME=tracker-admin \
  python3 sentinel-plugin.py
"""

import os
import sys
import json
import time
import signal
import logging
import threading
import urllib.request
import urllib.error
from datetime import datetime, timezone
from pathlib import Path

# ── 环境变量配置 ─────────────────────────────────────────────
SENTINEL_URL       = os.getenv("SENTINEL_URL", "http://localhost:9082")
SENTINEL_AUTH_TOKEN = os.getenv("SENTINEL_AUTH_TOKEN", "sentinel-plugin-secret")
SERVICE_NAME       = os.getenv("SENTINEL_SERVICE_NAME", "")
LOG_BASE_PATH      = os.getenv("SENTINEL_LOG_BASE_PATH", "")  # 日志文件根目录，用于解析相对路径
POLL_INTERVAL      = int(os.getenv("SENTINEL_POLL_INTERVAL", "10"))
FLUSH_INTERVAL     = int(os.getenv("SENTINEL_FLUSH_INTERVAL", "5"))
BATCH_SIZE         = int(os.getenv("SENTINEL_BATCH_SIZE", "10"))
LOG_LEVEL          = os.getenv("SENTINEL_LOG_LEVEL", "INFO").upper()

# 初始化日志
logging.basicConfig(
    level=getattr(logging, LOG_LEVEL, logging.INFO),
    format="%(asctime)s [sentinel-plugin] %(levelname)s %(message)s",
    stream=sys.stderr,
)
log = logging.getLogger("sentinel-plugin")


# ── 配置缓存 ─────────────────────────────────────────────────
class ConfigCache:
    """缓存最后一次拉取成功的配置，Sentinel 不可达时降级使用."""

    def __init__(self, cache_file: str | None = None):
        self.cache_file = cache_file
        self._lock = threading.Lock()
        self.enabled  = False
        self.log_files: list[str] = []

    def update(self, enabled: bool, log_files: list[str]):
        with self._lock:
            self.enabled = enabled
            self.log_files = list(log_files)
            if self.cache_file:
                try:
                    with open(self.cache_file, "w") as f:
                        json.dump({"enabled": enabled, "log_files": log_files}, f)
                except Exception:
                    pass

    def load_from_disk(self):
        """从磁盘恢复缓存（插件重启时）. """
        if not self.cache_file:
            return
        try:
            with open(self.cache_file) as f:
                data = json.load(f)
                with self._lock:
                    self.enabled = data.get("enabled", False)
                    self.log_files = data.get("log_files", [])
                log.info("Loaded cached config: enabled=%s files=%s", self.enabled, self.log_files)
        except FileNotFoundError:
            log.info("No cached config found")
        except Exception as e:
            log.warning("Failed to load cache: %s", e)

    def snapshot(self):
        with self._lock:
            return self.enabled, list(self.log_files)


def resolve_path(raw: str) -> str:
    """将配置中的路径解析为绝对路径。相对路径基于 LOG_BASE_PATH 或当前目录。"""
    p = Path(raw)
    if p.is_absolute():
        return str(p)
    if LOG_BASE_PATH:
        return str(Path(LOG_BASE_PATH) / raw)
    return str(Path.cwd() / raw)


# ── 配置轮询 ─────────────────────────────────────────────────
def fetch_config(auth_token: str) -> dict | None:
    """从 Sentinel 拉取服务配置."""
    url = f"{SENTINEL_URL}/api/v1/plugins/config?service={SERVICE_NAME}"
    try:
        req = urllib.request.Request(url, method="GET")
        req.add_header("Authorization", f"Bearer {auth_token}")
        req.add_header("Accept", "application/json")
        with urllib.request.urlopen(req, timeout=5) as resp:
            body = json.loads(resp.read().decode("utf-8"))
            if body.get("success") and body.get("data"):
                return body["data"]
            log.warning("Config response invalid: %s", body)
            return None
    except urllib.error.URLError as e:
        log.warning("Config fetch failed: %s", e)
        return None
    except Exception as e:
        log.error("Config fetch error: %s", e)
        return None


# ── 日志上报 ─────────────────────────────────────────────────
class LogSender:
    """批量上报原始日志行到 Sentinel."""

    def __init__(self):
        self._lock = threading.Lock()
        self._batch: list[str] = []
        self._sent = 0
        self._dropped = 0
        self._stop = threading.Event()

    def add(self, raw_line: str):
        with self._lock:
            self._batch.append(raw_line)
            if len(self._batch) >= BATCH_SIZE:
                self._flush_locked()

    def _flush_locked(self):
        if not self._batch:
            return
        batch = self._batch[:]
        self._batch.clear()
        # 释放锁再发送
        self._lock.release()
        try:
            self._send(batch)
        finally:
            self._lock.acquire()

    def _send(self, lines: list[str]):
        now = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"
        payload = []
        for line in lines:
            payload.append({
                "timestamp":    now,
                "level":        "ERROR",
                "error_code":   "LOG_LINE",
                "message":      line[:1000],
                "stack_trace":  "",
                "raw_log":      line,
                "trace_id":     "",
                "handler":      "",
                "file":         "",
                "line":         0,
                "service_name": SERVICE_NAME,
            })

        body = json.dumps(payload).encode("utf-8")
        for attempt in range(3):
            try:
                req = urllib.request.Request(
                    f"{SENTINEL_URL}/api/v1/ingest/errors",
                    data=body,
                    headers={"Content-Type": "application/json"},
                    method="POST",
                )
                with urllib.request.urlopen(req, timeout=10) as resp:
                    if 200 <= resp.status < 300:
                        self._sent += len(lines)
                        log.debug("Sent %d lines", len(lines))
                        return
            except Exception as e:
                log.debug("Ingest error (attempt %d/3): %s", attempt + 1, e)
            if attempt < 2:
                time.sleep(2 ** attempt)

        self._dropped += len(lines)
        log.debug("Dropped %d lines after retries", len(lines))

    def flush_timer(self):
        """定时刷新线程."""
        while not self._stop.wait(FLUSH_INTERVAL):
            with self._lock:
                self._flush_locked()

    def final_flush(self):
        with self._lock:
            self._flush_locked()

    def start(self):
        t = threading.Thread(target=self.flush_timer, daemon=True)
        t.start()

    def stop(self):
        self._stop.set()

    def stats(self):
        return self._sent, self._dropped


# ── 日志文件监听 ─────────────────────────────────────────────
class FileWatcher:
    """监听单个日志文件，逐行读取并发送到 LogSender."""

    def __init__(self, filepath: str, sender: LogSender, stop_event: threading.Event):
        self.filepath = filepath
        self.sender = sender
        self._stop = stop_event
        self._thread: threading.Thread | None = None

    def start(self):
        self._thread = threading.Thread(target=self._run, daemon=True, name=f"tail-{os.path.basename(self.filepath)}")
        self._thread.start()

    def _run(self):
        log.info("Watching: %s", self.filepath)
        while not self._stop.is_set():
            try:
                with open(self.filepath, "r", encoding="utf-8", errors="replace") as f:
                    f.seek(0, os.SEEK_END)
                    while not self._stop.is_set():
                        line = f.readline()
                        if line:
                            stripped = line.strip()
                            if stripped:
                                self.sender.add(stripped)
                        else:
                            self._stop.wait(0.5)
            except FileNotFoundError:
                log.warning("File not found, retry in 5s: %s", self.filepath)
                self._stop.wait(5)
            except Exception as e:
                log.error("Error watching %s: %s", self.filepath, e)
                self._stop.wait(5)

    def join(self, timeout=2):
        if self._thread and self._thread.is_alive():
            self._thread.join(timeout)


# ── 主控制器 ─────────────────────────────────────────────────
class Plugin:
    """插件主控制器: 轮询配置 → 管理文件监听 → 上报日志."""

    def __init__(self, auth_token: str, cache: ConfigCache):
        self.auth_token = auth_token
        self.cache = cache
        self.sender = LogSender()
        self._stop = threading.Event()
        self._watchers: dict[str, FileWatcher] = {}  # filepath → watcher

    def run(self):
        self.sender.start()
        # 先拉一次配置再进入主循环
        self._poll_and_sync()
        self._main_loop()

    def _main_loop(self):
        while not self._stop.is_set():
            self._stop.wait(POLL_INTERVAL)
            if self._stop.is_set():
                break
            self._poll_and_sync()

    def _poll_and_sync(self):
        data = fetch_config(self.auth_token)
        if data is None:
            return  # 拉取失败，使用缓存配置继续运行

        enabled = data.get("enabled", False)
        log_files = data.get("log_files", [])
        self.cache.update(enabled, log_files)

        if not enabled:
            self._stop_all_watchers()
            return

        # 比较时统一使用解析后的绝对路径
        desired = {resolve_path(fp) for fp in log_files}
        current = set(self._watchers.keys())

        if current != desired:
            self._sync_watchers(log_files)

    def _sync_watchers(self, log_files: list[str]):
        """根据最新文件列表重建 watchers."""
        # 解析为绝对路径
        resolved = {resolve_path(fp): fp for fp in log_files}
        to_remove = set(self._watchers.keys()) - set(resolved.keys())
        for abs_path in to_remove:
            log.info("Stopping watch: %s", abs_path)

        new_watchers = {}
        for abs_path, raw_path in resolved.items():
            if abs_path in self._watchers:
                new_watchers[abs_path] = self._watchers[abs_path]
            else:
                w = FileWatcher(abs_path, self.sender, self._stop)
                w.start()
                new_watchers[abs_path] = w
        self._watchers = new_watchers

    def _stop_all_watchers(self):
        self._watchers.clear()
        log.info("All watchers stopped (disabled)")

    def stop(self):
        log.info("Shutting down...")
        self._stop.set()
        self.sender.stop()
        self._watchers.clear()
        self.sender.final_flush()
        sent, dropped = self.sender.stats()
        log.info("Exited. Sent=%d Dropped=%d", sent, dropped)


# ── 入口 ─────────────────────────────────────────────────────
def main():
    if not SERVICE_NAME:
        log.fatal("SENTINEL_SERVICE_NAME is required")
        sys.exit(1)

    # 缓存文件路径：插件目录下 .sentinel-cache.json
    plugin_dir = Path(__file__).parent
    cache_file = str(plugin_dir / f".sentinel-cache-{SERVICE_NAME}.json")

    cache = ConfigCache(cache_file)
    cache.load_from_disk()

    plugin = Plugin(SENTINEL_AUTH_TOKEN, cache)

    def _shutdown(signum, frame):
        plugin.stop()

    signal.signal(signal.SIGINT, _shutdown)
    signal.signal(signal.SIGTERM, _shutdown)

    log.info("Sentinel Plugin v1.0  service=%s  server=%s  poll=%ds  flush=%ds  batch=%d",
             SERVICE_NAME, SENTINEL_URL, POLL_INTERVAL, FLUSH_INTERVAL, BATCH_SIZE)

    try:
        plugin.run()
    except KeyboardInterrupt:
        plugin.stop()


if __name__ == "__main__":
    main()
