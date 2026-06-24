package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// BuildChatContextForPolicy is the integration helper for BotMode_ChatMode.
//
// Usage in the chat path:
//
//	rawHistory := art.getHistory(ctx)
//	finalContext, strategyResult, err := memory.BuildChatContextForPolicy(ctx, rawHistory, agentInfo.ModelInfo.MemoryPolicy, tokenBudget)
//	// pass finalContext into model execution
//
// This keeps strategy selection outside of the main chat flow and ensures
// the model receives the final trimmed/summarized/filtered history.
func BuildChatContextForPolicy(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) ([]*schema.Message, *StrategyResult, error) {
	result, err := ApplyMemoryPolicy(ctx, history, policy, tokenBudget)
	if err != nil {
		return nil, nil, err
	}
	return result.Selected, result, nil
}
