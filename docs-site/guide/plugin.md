# 日志采集插件部署

Sentinel Plugin 是轻量级日志采集代理，独立运行于业务服务器，定时从 Sentinel 服务端拉取配置，根据配置监听目标日志文件，将原始日志行批量上报到 Sentinel 平台。

## 架构概览

```
┌─────────────────────┐        10s 轮询          ┌──────────────────────┐
│  Sentinel Platform  │ ◄─────────────────────── │  Sentinel Plugin     │
│  :9082              │ ──── 下发配置 ──────────► │  (独立进程, 无端口)    │
│                     │                          │                       │
│  /api/v1/plugins/   │        5s / 10条批量上报  │  ┌─ tail error.log   │
│    config           │ ◄─────────────────────── │  ├─ tail app.log     │
│                     │ ──── raw lines ───────── │  └─ tail ...         │
│  /api/v1/ingest/    │                          │                       │
│    errors           │                          │  环境变量配置          │
└─────────────────────┘                          └──────────────────────┘
```

## 特性

- **零侵入**: 不修改业务代码，不依赖特定日志格式
- **无端口**: 纯后台进程，只发起出站 HTTP 请求
- **配置驱动**: 通过 Sentinel Dashboard 管理，插件 10 秒自动同步
- **动态启停**: 增删日志文件无需重启插件
- **容错降级**: Sentinel 不可达时使用本地缓存配置继续采集
- **多实例支持**: 不同目录可启动多个实例，监控不同服务

## 部署方式

### 方式一: 作为基础设施 (推荐)

在服务器上全局部署一个插件实例，通过 `SENTINEL_LOG_BASE_PATH` 指定日志根目录。

```bash
# 1. 复制插件目录到服务器
cp -r auto-sentinel/plugin /opt/sentinel-plugin

# 2. 配置环境变量
cat > /opt/sentinel-plugin/.env << 'EOF'
SENTINEL_URL=http://sentinel.internal:9082
SENTINEL_AUTH_TOKEN=sentinel-plugin-secret
SENTINEL_SERVICE_NAME=tracker-admin
SENTINEL_LOG_BASE_PATH=/opt/app
EOF

# 3. 启动
cd /opt/sentinel-plugin && bash start.sh
```

### 方式二: 手动启动 (开发/测试)

在任意目录下手动启动，适合开发环境或临时调试。

```bash
cd auto-sentinel/plugin
SENTINEL_SERVICE_NAME=tracker-admin \
  SENTINEL_LOG_BASE_PATH=/path/to/project \
  bash start.sh
```

多个服务可启动多个实例：

```bash
# 终端 1
SENTINEL_SERVICE_NAME=hydra-pay \
  SENTINEL_LOG_BASE_PATH=/opt/hydra-pay \
  bash start.sh

# 终端 2
SENTINEL_SERVICE_NAME=hydra-wall \
  SENTINEL_LOG_BASE_PATH=/opt/hydra-wall \
  bash start.sh
```

## 环境变量

| 变量 | 必填 | 默认值 | 说明 |
|------|------|--------|------|
| `SENTINEL_SERVICE_NAME` | ✅ | - | 业务服务名称，需与 Sentinel 中注册的名称一致 |
| `SENTINEL_URL` | - | `http://localhost:9082` | Sentinel 平台地址 |
| `SENTINEL_AUTH_TOKEN` | - | `sentinel-plugin-secret` | 插件鉴权 Token |
| `SENTINEL_LOG_BASE_PATH` | - | 当前目录 | 日志文件根目录，用于解析相对路径 |
| `SENTINEL_POLL_INTERVAL` | - | `10` | 配置拉取间隔（秒） |
| `SENTINEL_FLUSH_INTERVAL` | - | `5` | 批量上报间隔（秒） |
| `SENTINEL_BATCH_SIZE` | - | `10` | 批量上报条数阈值 |
| `SENTINEL_LOG_LEVEL` | - | `INFO` | 插件自身日志级别 |

## 服务端配置

### 1. 注册服务

在 Sentinel Dashboard 中注册服务，或通过 API:

```bash
curl -X POST http://sentinel:9082/api/v1/services \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "tracker-admin",
    "display_name": "Tracker Admin",
    "owner_team": "tracker"
  }'
```

### 2. 配置日志采集

在 Dashboard → 服务配置 → 点击「配置」→ 展开「⚡ 日志采集」区域：

- 开启采集开关
- 填入日志文件路径（一行一个）

或通过 API:

```bash
curl -X PUT http://sentinel:9082/api/v1/services/tracker-admin/config \
  -H 'Content-Type: application/json' \
  -d '{
    "config_json": {
      "enabled": true,
      "log_files": [
        "logs/common_error.log",
        "logs/app.log"
      ]
    }
  }'
```

### 3. 设置鉴权 Token

在 Sentinel 服务端环境变量中配置：

```bash
PLUGIN_AUTH_TOKEN=sentinel-plugin-secret
```

插件请求配置时需携带 `Authorization: Bearer <token>` 头。

## 管理命令

```bash
# 启动
cd /path/to/plugin && bash start.sh

# 停止
kill $(cat sentinel-plugin.pid)

# 查看插件日志
tail -f sentinel-plugin.log

# 查看采集状态 (Sent=已上报 Dropped=丢弃)
grep -E 'Sent=|Dropped=' sentinel-plugin.log | tail -5
```

## 缓存与容灾

插件在本地保存一份配置缓存文件 `.sentinel-cache-{service_name}.json`。

**正常流程**:
1. 每 10 秒拉取一次配置
2. 拉取成功 → 更新缓存 → 匹配文件列表 → 动态启停监听
3. 配置无变化时保持现有监听不变

**容灾策略**:
- Sentinel 不可达 → 使用缓存配置继续运行
- 日志文件不存在 → 每 5 秒重试，不阻塞其他文件
- 上报失败 → 重试 3 次（指数退避），仍失败则丢弃
- 配置移除 → 停止对应文件监听

## 接入检查清单

| 检查项 | 状态 |
|--------|------|
| Sentinel 服务端已配置 `PLUGIN_AUTH_TOKEN` | ☐ |
| 业务服务已在 Sentinel 中注册 | ☐ |
| Dashboard 中已启用日志采集并配置文件路径 | ☐ |
| 插件已启动且日志显示 `Watching: ...` | ☐ |
| 写入测试错误后插件日志出现 `Sent N lines` | ☐ |
| Dashboard Issue 看板能看到对应错误 | ☐ |
