# Sentinel — AI 驱动的可观测性与自动修复平台

Sentinel 是一个 AI 驱动的错误监控与自动修复平台，帮助团队快速发现、诊断和修复线上问题。

## 项目结构

```
sentinel/
├── platform/       ← Go REST API (Gin + GORM + PostgreSQL)
├── ai-engine/      ← Python 错误分类引擎 (FastAPI + DeepSeek LLM)
├── sidecar/        ← Go 日志采集 Sidecar
├── dashboard/      ← Next.js 监控看板
├── docs/           ← 文档
├── dev.sh          ← 本地开发一键启动
└── docker-compose.yml
```

## 快速开始

### 环境要求

- Go 1.23+
- Python 3.10+
- Node.js 18+
- PostgreSQL 16

### 启动基础设施

```bash
docker compose up -d   # 启动 PostgreSQL
```

### 一键启动全部服务

```bash
./dev.sh
```

### 手动启动

```bash
# Platform API (:8082)
cd platform && cp .env.example .env && go run ./cmd/server

# AI Engine (:8083, 需要 DEEPSEEK_API_KEY)
cd ai-engine && pip install -r requirements.txt && python3 main.py

# Dashboard (:3000)
cd dashboard && npm install && npm run dev
```

## 架构

```
Service logs → Sidecar (tail/publish) → Platform (ingest) → AI Engine (classify)
                                                              ↓
                              Dashboard ← Platform (issue tracking ← Claude Code autofix)
```

| 组件 | 技术栈 | 端口 |
|------|--------|------|
| Platform | Go · Gin · GORM | 8082 |
| AI Engine | Python · FastAPI · DeepSeek | 8083 |
| Sidecar | Go | — |
| Dashboard | Next.js 14 · React 18 | 3000 |

## 许可证

Apache License 2.0
