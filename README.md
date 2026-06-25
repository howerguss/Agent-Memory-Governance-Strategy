# Agent Memory Governance Strategy

> 实习作业：为 Coze Studio 智能体实现可配置的记忆纳管策略。

## 目录结构

```
.
├── main.go                          # HTTP 服务入口
├── anthropic_caller.go              # LLM 调用实现（Anthropic API）
├── go.mod / go.sum
└── backend/
    ├── api/
    │   ├── handler/
    │   │   ├── handler.go           # HTTP Handler（创建/更新 Bot、Chat 管道接入）
    │   │   └── handler_test.go
    │   ├── model/app/
    │   │   ├── bot_common/
    │   │   │   ├── memory_policy.go # MemoryPolicy 数据模型（含向后兼容字段）
    │   │   │   └── agent_info.go    # BotInfo / BotInfoForUpdate
    │   │   └── developer_api/
    │   │       ├── draft_bot_create_request.go
    │   │       └── draft_bot_update_request.go
    │   └── proto/                   # Protobuf 定义（memory_policy.proto 等）
    └── domain/memory/manager/
        ├── interface.go             # Strategy 接口 & StrategyResult
        ├── factory.go               # 策略注册表（RegisterStrategy / GetStrategy）
        ├── manager.go               # Manager 外观层
        ├── apply.go                 # ApplyMemoryPolicy / BuildChatContextForPolicy
        ├── strategy_utils.go        # token 估算、轮次切分工具函数
        ├── short_strategy.go        # 滑动窗口策略
        ├── summarize_strategy.go    # 摘要压缩策略
        ├── hybrid_strategy.go       # 混合模式策略
        ├── importance_strategy.go   # 重要性过滤策略
        ├── llm_summarizer.go        # LLM Summarizer 实现
        ├── llm_importance_scorer.go # LLM ImportanceScorer 实现
        └── *_test.go                # 各策略单元测试
```

## 记忆策略

### 1. 滑动窗口（`short`）

保留最近 N 轮对话，超出部分直接丢弃。与原有 `HistoryRound` 字段完全兼容。

| 配置字段 | 说明 |
|---|---|
| `preserve_recent_rounds` | 保留最近 N 轮（以 user 消息计轮） |
| `preserve_recent_tokens` | 按 token 数保留（与 rounds 二选一） |
| `short.HistoryRound` | 旧字段兼容入口，语义不变 |

### 2. 摘要压缩（`summarize`）

对早期对话调用 LLM 生成摘要，注入 system 消息，同时保留近期原文。

| 配置字段 | 说明 |
|---|---|
| `preserve_recent_rounds` | 保留原文的最近 N 轮 |
| `preserve_recent_tokens` | 保留原文的 token 预算 |
| `summary_template_path` | 自定义摘要提示词文件路径（可选） |
| `max_compression_iterations` | 最大压缩迭代次数（防止无限循环） |

**幂等性**：已含 `<memory_summary_v1>` 标记的消息不会被重复压缩。

### 3. 混合模式（`hybrid`）

监控历史 token 占用，超过阈值时自动触发摘要压缩；低于阈值时退回到滑动窗口。含迟滞（hysteresis）逻辑，避免频繁反复压缩。

| 配置字段 | 说明 |
|---|---|
| `max_context_tokens` | token 上限（必填） |
| `compression_threshold` | 触发压缩的占用比例（默认 0.8） |
| `preserve_recent_rounds` | 压缩时保留的最近轮数 |
| `max_compression_iterations` | 最大迭代次数 |

### 4. 重要性过滤（`importance`）

为每条消息打分（0.0–1.0），低于阈值的消息被淘汰，保留高价值内容。分数由 LLM 打分（注入 `LLM_API_KEY` 时启用），无 LLM 时退回关键词启发式。

| 配置字段 | 说明 |
|---|---|
| `importance_threshold` | 保留阈值（默认 0.5） |

## MemoryPolicy 数据模型

```go
type MemoryPolicy struct {
    Type                     string         // "short" | "summarize" | "hybrid" | "importance"
    MaxContextTokens         *int           // 最大上下文 token 数
    CompressionThreshold     *float32       // 触发压缩的阈值比例（0.0–1.0）
    PreserveRecentRounds     *int           // 保留最近 N 轮原文
    PreserveRecentTokens     *int           // 保留最近 token 数（与 rounds 二选一）
    SummaryTemplatePath      *string        // 摘要提示词模板文件路径
    MaxCompressionIterations *int           // 最大压缩迭代次数
    ImportanceThreshold      *float32       // 重要性过滤阈值（0.0–1.0）
    Short                    map[string]any // 向后兼容旧 ShortMemoryPolicy 字段
}
```

## HTTP API

### POST /v1/bot/create

创建 Draft Bot，可携带 `memory_policy`。

```bash
curl -X POST http://localhost:8080/v1/bot/create \
  -H 'Content-Type: application/json' \
  -d '{
    "space_id": 1,
    "name": "MyBot",
    "memory_policy": {
      "type": "hybrid",
      "max_context_tokens": 4096,
      "compression_threshold": 0.75,
      "preserve_recent_rounds": 3,
      "max_compression_iterations": 5
    }
  }'
# → {"data":{"bot_id":1}}
```

### POST /v1/bot/update

更新 Bot 的 `memory_policy`（及其他字段），所有字段均为可选。

```bash
curl -X POST http://localhost:8080/v1/bot/update \
  -H 'Content-Type: application/json' \
  -d '{
    "bot_id": 1,
    "memory_policy": {
      "type": "importance",
      "importance_threshold": 0.6
    }
  }'
# → {"data":{"has_change":true}}
```

### POST /v1/chat

**ChatMode 管道接入点**。接收完整历史，应用 Bot 对应的记忆策略，返回裁剪/压缩后的上下文（实际系统中此结果会被转发给 LLM）。

```bash
curl -X POST http://localhost:8080/v1/chat \
  -H 'Content-Type: application/json' \
  -d '{
    "bot_id": 1,
    "token_budget": 2048,
    "history": [
      {"role": "user",      "content": "项目截止日期是什么时候？"},
      {"role": "assistant", "content": "Q3 末。"},
      {"role": "user",      "content": "哦好的 lol"},
      {"role": "assistant", "content": "随时问我！"},
      {"role": "user",      "content": "再说一下截止日期"}
    ]
  }'
```

响应示例（hybrid 策略触发摘要）：

```json
{
  "final_context": [
    {"role": "system",    "content": "<memory_summary_v1> iter=1\n用户询问项目截止日期，答复为 Q3 末。随后用户发出非正式回应。"},
    {"role": "user",      "content": "再说一下截止日期"}
  ],
  "strategy_applied": "hybrid",
  "summary": {
    "content": "用户询问项目截止日期，答复为 Q3 末。随后用户发出非正式回应。",
    "iterations": 1,
    "meta": {"triggered_by": "hybrid", "usage": 42}
  },
  "token_estimate": 78
}
```

## 快速启动

```bash
# 无 LLM（降级模式，摘要不生效，重要性用关键词启发式）
go run . 

# 带 LLM（摘要压缩和重要性打分均启用）
LLM_API_KEY=sk-ant-xxx go run .

# 指定端口 & 模型
PORT=9090 LLM_MODEL=claude-opus-4-6 LLM_API_KEY=sk-ant-xxx go run .
```

健康检查：

```bash
curl http://localhost:8080/healthz
# → {"status":"ok"}
```

## 运行测试

```bash
# 所有策略单元测试
cd backend && go test ./domain/memory/manager/... -v

# Handler 测试
cd backend && go test ./api/handler/... -v

# 带覆盖率
cd backend && go test ./... -cover
```

## 设计说明

### 向后兼容

原 `ShortMemoryPolicy` 通过 `MemoryPolicy.Short map[string]any` 保持兼容。所有策略实现都优先读取新字段（`PreserveRecentRounds`），若未设置则回退读取 `Short["HistoryRound"]`，已有字段语义不变。

### 幂等性

摘要压缩通过 `<memory_summary_v1> iter=N` 标记已压缩消息。再次执行策略时检测到标记即跳过，不会产生重复摘要。`MaxCompressionIterations` 字段进一步限制迭代上限。

### 降级设计

- `SummarizerImpl == nil`（未注入 LLM）时，summarize/hybrid 策略直接返回原始历史，不报错。
- `ImportanceScorerImpl == nil` 时，importance 策略使用关键词启发式打分。
- LLM 调用出错时，`LLMImportanceScorer` 自动降级为关键词评分，保证管道不中断。

### 扩展新策略

1. 在 `backend/domain/memory/manager/` 新建 `xxx_strategy.go`，实现 `Strategy` 接口。
2. 在 `init()` 里调用 `RegisterStrategy("xxx", ...)` 完成注册。
3. 在 `MemoryPolicy.Type` 传入 `"xxx"` 即可使用。

无需修改 Manager、Handler 或 apply.go。