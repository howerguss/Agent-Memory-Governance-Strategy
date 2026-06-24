package memory

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// Manager is a thin facade that selects and executes strategies.
type Manager struct{}

// NewManager creates a Manager instance.
func NewManager() *Manager {
	return &Manager{}
}

// SelectHistory runs the configured strategy and returns the final context and optional summary/meta.
func (m *Manager) SelectHistory(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error) {
	if policy == nil {
		// default fallback: short behavior
		return &StrategyResult{Selected: history}, nil
	}
	st := GetStrategy(policy.Type)
	return st.Execute(ctx, history, policy, tokenBudget)
}
