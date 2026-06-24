package memory

import (
"context"

"github.com/cloudwego/eino/schema"
"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// shortStrategy is the compatibility strategy that implements the sliding-window
// behavior. It will try to read HistoryRound from policy.Short["HistoryRound"] or
// use policy.PreserveRecentRounds if present. If none present, it returns history unchanged.
type shortStrategy struct{}

// NewShortStrategy constructs the default short strategy.
func NewShortStrategy() Strategy {
return &shortStrategy{}
}

func init() {
RegisterStrategy("short", func() Strategy { return NewShortStrategy() })
}

// Execute implements selection by preserving the last N rounds. A "round" is
// approximated by counting user messages from the end.
func (s *shortStrategy) Execute(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error) {
if history == nil || len(history) == 0 {
return &StrategyResult{Selected: history}, nil
}

var rounds int
preserveTokens := 0
if policy != nil {
if policy.PreserveRecentRounds != nil {
rounds = *policy.PreserveRecentRounds
} else if policy.PreserveRecentTokens != nil {
preserveTokens = *policy.PreserveRecentTokens
} else if policy.Short != nil {
if v, ok := policy.Short["HistoryRound"]; ok {
switch t := v.(type) {
case int:
rounds = t
case int32:
rounds = int(t)
case int64:
rounds = int(t)
case float32:
rounds = int(t)
case float64:
rounds = int(t)
}
}
}
}

if rounds <= 0 && preserveTokens <= 0 {
return &StrategyResult{Selected: history}, nil
}

var keepStart int
if preserveTokens > 0 {
keepStart = findPreserveStartByTokens(history, preserveTokens)
} else {
keepStart = findPreserveStartByRounds(history, rounds)
}

if keepStart <= 0 {
return &StrategyResult{Selected: history}, nil
}

return &StrategyResult{Selected: history[keepStart:]}, nil
}
