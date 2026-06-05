# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository overview

Sentinel (星河哨兵) is an AI-powered error observability and auto-fix platform, originally part of the Star-River project and now a standalone service.

```
sentinel/
├── platform/       ← Go REST API (Gin + GORM + PostgreSQL)
│   ├── cmd/server/main.go          Entrypoint
│   ├── internal/handler/           Request handlers (constructor DI)
│   ├── internal/model/             GORM models (UUID PKs)
│   ├── internal/autofix/           Claude Code auto-fix pipeline
│   ├── internal/deepdiagnose/      Claude Code deep root-cause analysis
│   ├── internal/triage/            HTTP client to AI Engine
│   ├── internal/notify/            DingTalk webhook notifications
│   ├── internal/middleware/        CORS, logging, recovery
│   ├── internal/config/            Env-var based config
│   ├── internal/database/          Postgres connection + AutoMigrate
│   └── pkg/                        response (unified JSON), errors (AppError)
├── ai-engine/      ← Python error classifier (FastAPI + DeepSeek LLM)
│   ├── main.py                    POST /api/v1/triage
│   └── triage/                    classifier, models, prompts
├── sidecar/        ← Go log tailer → platform ingest
│   └── Channel-based: tailer → entries → publisher (batch send)
├── dashboard/      ← Next.js 14 monitoring UI (xterm.js terminal)
├── docs/           ← Documentation
├── dev.sh          ← One-command local dev startup
└── docker-compose.yml
```

## Build & run

### Infrastructure

```bash
docker compose up -d   # PostgreSQL 16 on :5433, DB: sentinel
```

### Full dev environment

```bash
./dev.sh   # Starts platform (:8082) + ai-engine (:8083) + dashboard (:3000)
```

### Individual commands

```bash
# Platform
cd platform && go run ./cmd/server          # :8082
cd platform && go build ./cmd/server
cd platform && go test ./... -count=1

# AI Engine (needs DEEPSEEK_API_KEY env var)
cd ai-engine && pip install -r requirements.txt && python3 main.py  # :8083

# Sidecar
cd sidecar && go build ./cmd/main.go

# Dashboard
cd dashboard && npm install && npm run dev   # :3000
```

## Architecture

### Data flow

```
Service logs → Sidecar (tail/publish) → Platform (POST /api/v1/ingest/errors)
                                              ↓
                                         AI Engine (POST /api/v1/triage → DeepSeek LLM)
                                              ↓
                                         Issue created (threshold: 10+ in 5 min)
                                              ↓
                                         Deep diagnosis (high/critical → Claude Code)
                                              ↓
                                         Auto-fix (approved → git worktree → Claude Code → tests → PR)
```

### API routes (Platform)

All under `/api/v1/`:
- `POST /ingest/errors` — batch ingest error logs
- `GET /issues`, `GET /issues/:id`, `GET /issues/:id/timeline` — issue tracking
- `POST /issues/:id/approve`, `POST /issues/:id/reject` — review workflow (approve triggers autofix)
- `GET /services`, `POST /services`, `GET /services/:name`, `PUT /services/:name/config` — service registry
- `GET /stats/overview` — dashboard stats
- `GET /safety-rules`, `POST /safety-rules`, `DELETE /safety-rules/:id` — safety rules
- `GET /settings`, `POST /settings` — platform settings

### Key patterns

- **Handler DI:** `NewXxxHandler(db, clients...)` constructor injection
- **Unified response:** `{success: bool, data: any, error: {code, message}, pagination: {...}}`
- **Error model:** `AppError` with code constants (ValidationError, NotFound, InternalError, etc.)
- **Error dedup:** SHA-256 signature from `service|errorCode|file|message`
- **Threshold creation:** Issues auto-created at 10+ occurrences in 5 min, then every 50th
- **AI triage:** async goroutine calls AI Engine → updates issue with category/severity/fix suggestion
- **Deep diagnosis:** triggered for high/critical issues → `claude -p` with source + docs context
- **Auto-fix pipeline:** git worktree (isolated) → Claude Code fix → run tests → commit → push → `gh pr create`
- **Notification:** DingTalk webhook for issue creation and approval

## Key conventions

- **Go module path:** `github.com/hydra/sentinel-service` (platform), `github.com/hydra/sentinel-sidecar` (sidecar)
- **Go version:** 1.23
- **Config:** env-vars only, no config files. Copy `.env.example` → `.env`
- **Database:** GORM AutoMigrate on startup, no migration files
- **Ports:** platform 8082, ai-engine 8083, dashboard 3000
- **AI Engine:** requires `DEEPSEEK_API_KEY` env var; uses `deepseek-chat` model
- **Graceful shutdown:** SIGINT/SIGTERM → 30s timeout
