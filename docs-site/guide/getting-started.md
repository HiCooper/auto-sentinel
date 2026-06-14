# 服务接入指南

新服务接入星河哨兵只需三步。本文档以 `hydra-pay` 为例，展示完整接入流程。

## 接入前提

- 服务有**文件日志输出**（任何格式均可，推荐 logback / JSON）
- 服务有 GitHub 仓库
- 了解服务的核心模块和安全边界

## Step 1: 配置错误日志

确保服务的错误日志输出到文件。无需特定格式，**任何格式均可**。

### Java 服务 (Logback) — 推荐

```xml
<!-- logback-spring.xml -->
<appender name="ERROR_FILE" class="ch.qos.logback.core.rolling.RollingFileAppender">
    <file>logs/common_error.log</file>
    <filter class="ch.qos.logback.classic.filter.ThresholdFilter">
        <level>ERROR</level>
    </filter>
    <encoder>
        <pattern>%d{yyyy-MM-dd HH:mm:ss.SSS} [%thread] %-5level %logger{36} - %msg%n</pattern>
    </encoder>
    <rollingPolicy class="ch.qos.logback.core.rolling.SizeAndTimeBasedRollingPolicy">
        <fileNamePattern>logs/common_error.%d{yyyy-MM-dd}.%i.log</fileNamePattern>
        <maxFileSize>50MB</maxFileSize>
        <maxHistory>30</maxHistory>
    </rollingPolicy>
</appender>

<root level="INFO">
    <appender-ref ref="ERROR_FILE"/>
</root>
```

### Go 服务 (JSON)

```go
// middleware/logger.go
func LoggerMiddleware() gin.HandlerFunc {
    return gin.LoggerWithFormatter(func(params gin.LogFormatterParams) string {
        log := map[string]interface{}{
            "timestamp":  params.TimeStamp.Format(time.RFC3339),
            "level":      "info",
            "method":     params.Method,
            "path":       params.Path,
            "status":     params.StatusCode,
        }
        b, _ := json.Marshal(log)
        return string(b) + "\n"
    })
}
```

## Step 2: 在 Dashboard 注册服务

登录 Sentinel Dashboard → 服务配置 → 添加服务，或通过 API:

```bash
curl -X POST http://sentinel:9082/api/v1/services \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "hydra-pay",
    "display_name": "Hydra 支付网关",
    "owner_team": "payment-team"
  }'
```

然后配置日志采集：

```bash
curl -X PUT http://sentinel:9082/api/v1/services/hydra-pay/config \
  -H 'Content-Type: application/json' \
  -d '{
    "config_json": {
      "enabled": true,
      "log_files": ["logs/common_error.log"]
    }
  }'
```

> 也可以在 Dashboard → 服务配置 → 点击「配置」→ 展开「⚡ 日志采集」区域，可视化配置。

## Step 3: 部署日志采集插件

在业务服务器上部署 Sentinel Plugin：

```bash
# 1. 复制插件
cp -r auto-sentinel/plugin /opt/sentinel-plugin

# 2. 配置
cat > /opt/sentinel-plugin/.env << 'EOF'
SENTINEL_URL=http://sentinel:9082
SENTINEL_AUTH_TOKEN=sentinel-plugin-secret
SENTINEL_SERVICE_NAME=hydra-pay
SENTINEL_LOG_BASE_PATH=/opt/hydra-pay
EOF

# 3. 启动
cd /opt/sentinel-plugin && bash start.sh
```

插件启动后会在 10 秒内从 Sentinel 拉取配置，并开始监听 `logs/common_error.log`。

> 详细部署说明 → [日志采集插件部署](/guide/plugin)

## 验证接入

### 1. 检查插件状态

```bash
tail -f /opt/sentinel-plugin/sentinel-plugin.log
# Watching: /opt/hydra-pay/logs/common_error.log
```

### 2. 触发测试错误

```bash
# 往日志文件写入一条 ERROR
echo "2026-06-14 10:00:00.000 [main] ERROR com.example.Test - Test error" >> /opt/hydra-pay/logs/common_error.log
```

### 3. 在 Dashboard 查看

登录 Dashboard → Issue 看板，等待最多 5 秒即可看到对应的错误记录。

## 接入检查清单

| 检查项 | 状态 |
|--------|------|
| 错误日志已输出到文件 | ☐ |
| Sentinel 服务端已配置 `PLUGIN_AUTH_TOKEN` | ☐ |
| 服务已在 Dashboard 注册并启用日志采集 | ☐ |
| 插件已部署且日志显示 `Watching: ...` | ☐ |
| 写入测试错误后插件日志出现 `Sent N lines` | ☐ |
| Dashboard 能收到测试错误 | ☐ |
| 通知 webhook 配置正确 | ☐ |

## 后续步骤

- 接入后观察 1 周，确认 AI 分类准确率
- 根据实际错误模式调整安全规则 → [安全规则](/guide/safety-rules)
- Phase 3 阶段开启自动修复功能 → [自动修复工作流](/dev/auto-fix-workflow)
