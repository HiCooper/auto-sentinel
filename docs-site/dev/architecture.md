# 架构详解

星河哨兵（Star-River Sentinel）是一套通用的 AI 自动化 Issue 监控与自愈平台。本文档描述其整体架构、核心组件、数据流和安全设计。

## 整体架构图

```
┌──────────────────────────────────────────────────────────────────┐
│                    星河哨兵 (Sentinel) 平台层                      │
│                                                                  │
│  ┌──────────────┐   ┌──────────────┐   ┌────────────────────┐   │
│  │ Ingest API   │   │ AI Triage    │   │ Auto Fix Pipeline  │   │
│  │ POST /ingest │──▶│ Engine       │──▶│ (Claude Code CLI)  │   │
│  │ (Go + Gin)   │   │ (Python)     │   │                    │   │
│  └──────┬───────┘   └──────────────┘   └────────────────────┘   │
│         │                   │                     │              │
│         ▼                   ▼                     ▼              │
│  ┌────────────────────────────────────────────────────────────┐  │
│  │                       存储层                                │  │
│  │  PostgreSQL (issues/signatures/services/config)             │  │
│  └────────────────────────────────────────────────────────────┘  │
│         ▲                                                        │
│         │                                                        │
│  ┌──────┴──────────┐    ┌─────────────────────────────────────┐ │
│  │ Plugin Config   │    │  Management Dashboard (Next.js)      │ │
│  │ GET /plugins/   │    │  · Issue 看板 · 服务配置              │ │
│  │   config        │    │  · 日志采集开关 · 统计面板            │ │
│  └──────┬──────────┘    └─────────────────────────────────────┘ │
└─────────┼───────────────────────────────────────────────────────┘
          │                             ▲
   10s 轮询│ (Bearer Token)              │ 原始日志上报
          │                             │ POST /ingest/errors
┌─────────┴─────────────────────────────┴─────────────────────────┐
│                    业务服务器 (Host)                              │
│                                                                  │
│  ┌──────────────────────┐       ┌──────────────────────┐        │
│  │  Sentinel Plugin     │       │  Sentinel Plugin     │        │
│  │  (tracker-admin)     │       │  (hydra-pay)         │        │
│  │  · tail error.log    │       │  · tail error.log    │        │
│  │  · tail app.log      │       │  · tail app.log      │        │
│  │  · 批量上报           │       │  · 批量上报           │        │
│  │  · 缓存降级           │       │  · 缓存降级           │        │
│  └──────────────────────┘       └──────────────────────┘        │
└──────────────────────────────────────────────────────────────────┘
```

## 核心组件

### Sentinel Plugin (Python) — 日志采集

独立运行的轻量级日志采集代理，**零侵入**采集业务服务的错误日志。

**运行方式**：独立进程（无需 Sidecar 容器），一个插件实例对应一个业务服务。

**核心职责**：

| 模块 | 职责 |
|------|------|
| ConfigPoller | 每 10s 从 Sentinel 拉取服务配置（日志文件列表、启用状态） |
| FileWatcher | 以 `tail -f` 方式监听目标日志文件，支持日志轮转 |
| BatchSender | 5s / 10 条批量上报原始日志行到 Ingest API |
| AuthMiddleware | Bearer Token 鉴权，Token 由服务端统一管理 |
| CacheStore | 本地磁盘缓存配置，Sentinel 不可达时降级运行 |

**核心设计**：
- **无端口**：只发起出站 HTTP 请求，不暴露端口
- **配置驱动**：通过 Dashboard 管理，插件自动同步，增删文件无需重启
- **多实例**：同一服务器可启动多个实例，监控不同服务
- **容错**：网络故障不影响采集（缓存降级），上报失败自动丢弃

**资源消耗**：内存 < 20MB，CPU < 0.05 core。

### sentinel-sidecar (Go) — 已废弃

早期版本的"传感器"，通过容器 sidecar 模式部署，依赖结构化 JSON 日志和 Redis 消息队列。已被 Sentinel Plugin 替代，保留文档僅供参考。

### Log Ingest Pipeline (Go)

消费错误流，标准化入库，聚合阈值判断。

| 模块 | 职责 |
|------|------|
| Consumer | 批量消费消息队列 |
| ClickHouseWriter | 批量写入原始错误 (TTL 90 天) |
| SignatureAggregator | Redis ZSET 滑动窗口计数 (5 分钟窗口) |
| ThresholdDetector | 签名频次触发阈值 → 创建或更新 Issue |
| IssueManager | Issue 状态机管理 |

### AI Triage Engine (Python + FastAPI)

LLM 驱动的智能分诊，是整个系统的"大脑"。

**为什么选 Python**：LLM 生态成熟（LangChain、LiteLLM），适合快速迭代的 AI 逻辑。不涉及高并发场景。

**LLM 策略**：

| 阶段 | Provider | 用途 |
|------|----------|------|
| Phase 1-2 | DeepSeek V4 Pro | 错误分类 + 复杂分析 |
| Phase 3+ | 可扩展 Qwen / Ollama 等 | 多模型切换，降低成本 |

**AI 分析输出**：

```json
{
  "category": "channel",
  "severity": "high",
  "auto_fixable": "no",
  "suspected_location": "internal/channel/alipay/alipay.go:89",
  "fix_suggestion": "Alipay 沙箱环境 endpoint 响应超时，建议检查 gateway 连通性...",
  "confidence": 92
}
```

### Auto Fix Pipeline (Shell + Claude Code CLI)

对低风险 issue 自动生成修复代码并提交 PR。

**为什么选 Claude Code CLI**：Anthropic API 在国内网络环境不稳定，Claude Code CLI 作为本地工具可以正常使用，且内置了代码读写、测试运行、迭代修复的完整 agent 能力，无需自己实现 agent 循环。

**执行流程**：

1. 接收 issue → 查询详情 + 错误上下文
2. **安全检查**（最先执行，一票否决）
3. 通过 → clone repo → 创建分支 `sentinel/auto-fix-{issue_id}`
4. 调用 Claude Code CLI 非交互模式生成代码补丁：
   ```bash
   claude -p "修复以下 bug: {issue.ai_fix_suggestion}。\
   只修改必要代码，不要重构。完成后运行 go test ./... 验证。" \
   --allowedTools "Read,Edit,Bash" --verbose
   ```
5. 检查 diff 变更范围 → 运行测试 → 通过 → 提交 + Push + 创建 PR
6. 测试失败 → 将失败日志作为上下文重新调用 CLI (最多 2 次) → 仍失败则降级到人工审批

### Management Dashboard (Next.js + React)

与现有 `wall-admin` 技术栈一致（Next.js + React + TypeScript）。

**页面结构**：

| 页面 | 功能 |
|------|------|
| Issue 看板 | 卡片视图，按 severity 排序，多维度筛选 |
| Issue 详情 | 错误堆栈、AI 分析、修复建议、操作时间线 |
| 审批队列 | 待人工决策的 issue，一键 Approve/Reject/Assign |
| 修复追踪 | PR 状态追踪，修复效果验证 |
| 服务配置 | 在线管理 sentinel.yaml，安全规则配置 |
| 统计面板 | MTTR、自动修复成功率、AI 准确率、错误趋势 |

## 数据库设计

### PostgreSQL 核心表

| 表名 | 用途 | 关键字段 |
|------|------|----------|
| `sentinel_services` | 服务注册 | name, repo_url, config_json |
| `error_signatures` | 错误签名聚合 | signature, service_name, occurrence_count |
| `sentinel_issues` | Issue 记录 | title, severity, ai_*, fix_*, review_* |
| `issue_timeline` | 审计时间线 | issue_id, event_type, metadata |
| `fix_history` | 修复历史 | commit_sha, pr_url, test_passed, retry_count |
| `safety_rules` | 安全规则 | rule_type (path/kw), rule_value, priority |

### ClickHouse (原始错误冷存储)

列式存储 + TTL 90 天自动过期，按 `(service_name, signature, timestamp)` 排序。

### Redis 用途

| 数据结构 | Key Pattern | 用途 | TTL |
|----------|-------------|------|-----|
| Sorted Set | `sentinel:window:{sig}` | 滑动窗口计数 | 15 min |
| String | `sentinel:dedup:{sig}` | Issue 创建去重 | 10 min |

## 6 层安全防护

```
第一层: 全局黑名单 (safety_rules 表 → path_blacklist)
  → 匹配 → 立即拒绝自动修复

第二层: 服务级黑名单 (sentinel.yaml → safety.extra_blacklist_paths)
  → 匹配 → 立即拒绝自动修复

第三层: AI 评估 (auto_fixable = no 或 confidence < 60%)
  → 路由到人工审批

第四层: 严重性阈值 (severity = critical / high)
  → 路由到人工审批

第五层: 变更范围检查 (diff > 50 行 或 涉及 > 3 个文件)
  → 路由到人工审批

第六层: CI Gate (test + lint + build 全部通过)
  → PR 设置 required reviewers + CODEOWNERS
```

### 绝对不可自动修改的路径

```
**/ledger/**          # 记账核心
**/settlement/**      # 结算核心
**/refund*            # 退款逻辑
**/callback*          # 支付回调处理
**/middleware/auth*   # 安全认证
**/jwt/**             # JWT 密钥
**/migrate*           # 数据库迁移
**/.env*              # 环境配置
**/payment_service.go # 支付核心逻辑
```

### PR 保护规则 (GitHub)

```
sentinel/auto-fix-* 分支:
  - 至少 1 人 Code Review
  - 必须通过 CI (test + lint + build)
  - 禁止直接 push，必须 squash merge
```
