# 技术架构

星河哨兵（Star-River Sentinel）是一套通用的 AI 自动化 Issue 监控与自愈平台。

## 设计目标

| 目标 | 说明 |
|------|------|
| **服务无关** | 新服务接入只需配置文件，无需写代码 |
| **智能分诊** | LLM 驱动的错误分类、去重、严重性评估 |
| **自动修复** | 低风险 bug 自动生成修复代码并提交 PR |
| **安全可控** | 多层安全边界，涉及支付/结算/认证的代码绝不自动修改 |
| **人工兜底** | 高风险 issue 推送管理后台，由人工决策 |

## 整体架构

星河哨兵采用 **Platform Layer + Service Adapter** 模式：

- **平台层**：通用引擎，负责日志采集、AI 分诊、自动修复、Dashboard 展示
- **Sidecar**：每个业务服务旁路的轻量进程，负责日志采集和错误富化
- **sentinel.yaml**：服务适配器配置文件，声明服务元数据和安全边界

## 全链路数据流

```
Step 1: Error 产生
  业务服务 → panic recovery / error middleware → 结构化日志 (JSON, stdout)

Step 2: Sidecar 采集
  sentinel-sidecar tail stdout → 过滤 error/fatal
  → 计算签名 SHA256(service|error_code|stack_frame|normalized_msg)
  → 推送消息队列

Step 3: Log Ingest
  消费 → 写 ClickHouse (冷存储)
  → 更新 PostgreSQL error_signatures (occurrence_count +1)
  → 阈值触发 → 创建/更新 Issue

Step 4: AI Triage
  → LLM 分类 + 严重性评估 + 可修复性判断
  → auto_fixable=yes + severity∈{low,medium} → sentinel.fix.auto
  → auto_fixable=no 或 severity∈{high,critical} → sentinel.fix.review

Step 5a: Auto Fix
  安全检查 → clone → LLM 修复 → go test → git push → 创建 PR

Step 5b: Human Review
  推送 Dashboard 审批队列 → 通知 (Slack/钉钉/企微)
  → Approve/Reject/Assign

Step 6: 反馈闭环
  PR 合并 → webhook 触发 → 更新 issue 状态 → 记录修复效果
  → 反馈给 AI 模型持续优化
```

## Error Signature 去重

为避免告警风暴，系统会将相同模式的错误归并到同一 Issue：

```
signature = SHA256(
    service_name + "|" +
    error_code + "|" +
    normalized_stack_top_frame + "|" +
    simplified_message(
        前 80 字符,
        数字 → *,
        UUID → *,
        金额 → *,
        时间戳 → *
    )
)
```

**示例**：

| 原始消息 | 归一化后 | 相同签名? |
|----------|----------|----------|
| `order abc-123 timeout 30s` | `order * timeout *` | ✅ |
| `order def-456 timeout 45s` | `order * timeout *` | ✅ |
| `order abc-123 refund failed` | `order * refund failed` | ❌ (不同模式) |

## 技术选型

| 决策点 | 选择 | 理由 |
|--------|------|------|
| 平台层语言 | Go | 与现有服务一致，复用 Gin + GORM 模式 |
| AI 层语言 | Python | LLM 生态最佳，LangChain/LiteLLM 快速迭代 |
| Dashboard | Next.js + React | 与 wall-admin 技术栈一致 |
| 消息队列 | Redis Streams → Kafka | 先轻后重，按需升级 |
| 原始日志存储 | ClickHouse | 列式存储 + TTL 自动过期 |
| LLM Provider | DeepSeek V4 Pro → 可扩展 Qwen/Ollama | 主力模型 DeepSeek，后续支持多模型切换 |
| 服务鉴权 | HMAC | 轻量，不需要 OAuth 全套 |

## 实施路线图

| 阶段 | 时间 | 目标 | 关键产出 |
|------|------|------|----------|
| **Phase 1** | Week 1-2 | "能看见" | 统一日志格式 + Sidecar + Log Ingest + 基础 Dashboard |
| **Phase 2** | Week 3-4 | "能判断" | AI Triage Engine + 阈值触发 + 通知集成 |
| **Phase 3** | Week 5-7 | "能自愈" | Auto Fix Pipeline + 审批工作流 + CI 集成 |
| **Phase 4** | Week 8+ | "更聪明" | 模型微调 + 多服务接入 + 根因分析 + 预测告警 |

## 风险与缓解

| 风险 | 缓解措施 |
|------|----------|
| AI 误判导致错误修复合并 | 多层安全边界 + 黑名单 + 必须 Code Review + CI 全过 |
| LLM API 成本过高 | DeepSeek V4 Pro 性价比高；Phase 3 后可切换本地模型进一步降本 |
| 告警风暴 | Signature 去重 + 滑动窗口阈值 + Issue 创建去重 |
| Sidecar 资源消耗 | Go 实现，极轻量；仅做 tail+富化，不做存储 |
| 新服务接入门槛高 | 只需配置 sentinel.yaml；提供 `sentinel init` 模板工具 |
