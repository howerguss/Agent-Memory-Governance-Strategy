package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// ResolveStrategyType returns the effective strategy type for a memory policy.
// If the policy is nil or no type is specified, it falls back to short memory behavior.
func ResolveStrategyType(policy *bot_common.MemoryPolicy) string {
	if policy == nil || policy.Type == "" {
		return bot_common.MemoryPolicyTypeShort
	}
	return policy.Type
}

// ApplyMemoryPolicy selects the final context using the configured memory strategy.
// This function is intended to be the integration boundary for BotMode_ChatMode.
func ApplyMemoryPolicy(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error) {
	strategyType := ResolveStrategyType(policy)
	if policy == nil {
		policy = &bot_common.MemoryPolicy{}
	}
	// Use a copy so the caller's policy object is not mutated.
	effective := *policy
	effective.Type = strategyType

	mgr := NewManager()
	return mgr.SelectHistory(ctx, history, &effective, tokenBudget)
}
