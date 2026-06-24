package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// Summary contains optional summary content produced by a strategy.
type Summary struct {
	Content string         `json:"content,omitempty"`
	Runs    []int64        `json:"runs,omitempty"` // source run ids that were summarized
	Meta    map[string]any `json:"meta,omitempty"`
	Iters   int            `json:"iterations,omitempty"`
}

// StrategyResult is the outcome of strategy execution.
type StrategyResult struct {
	Selected  []*schema.Message     `json:"selected,omitempty"`
	Summary   *Summary              `json:"summary,omitempty"`
	Decisions []*ImportanceDecision `json:"decisions,omitempty"`
	Meta      map[string]any        `json:"meta,omitempty"`
}

// Strategy defines a pluggable memory strategy.
// Execute takes raw history, policy config and token budget, and returns selected context and optional summary/meta.
type Strategy interface {
	Execute(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error)
}
