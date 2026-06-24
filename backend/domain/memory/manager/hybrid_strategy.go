package memory

import (
	"context"
	"math"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// hybridStrategy decides whether to compress based on token budget and threshold.
// It applies hysteresis to avoid repeated compress/decompress cycles.
type hybridStrategy struct{}

func NewHybridStrategy() Strategy {
	return &hybridStrategy{}
}

func init() {
	RegisterStrategy("hybrid", func() Strategy { return NewHybridStrategy() })
}

func (h *hybridStrategy) Execute(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error) {
	if history == nil || len(history) == 0 {
		return &StrategyResult{Selected: history}, nil
	}

	// must have a MaxContextTokens to make auto decision
	if policy == nil || policy.MaxContextTokens == nil || *policy.MaxContextTokens <= 0 {
		// fallback to short behavior
		return &StrategyResult{Selected: history}, nil
	}

	maxTokens := *policy.MaxContextTokens
	threshold := 0.8
	if policy.CompressionThreshold != nil {
		threshold = float64(*policy.CompressionThreshold)
	}

	// hysteresis offset when a previous summary exists
	hysteresisOffset := 0.15

	usage := estimateTokens(history)

	// determine preserved rounds or token budget
	preserve := 1
	preserveTokens := 0
	if policy.PreserveRecentRounds != nil {
		preserve = *policy.PreserveRecentRounds
	} else if policy.PreserveRecentTokens != nil {
		preserveTokens = *policy.PreserveRecentTokens
	} else if policy.Short != nil {
		if v, ok := policy.Short["HistoryRound"]; ok {
			switch t := v.(type) {
			case int:
				preserve = t
			case int32:
				preserve = int(t)
			case int64:
				preserve = int(t)
			case float32:
				preserve = int(t)
			case float64:
				preserve = int(t)
			}
		}
	}

	// if a summary is already present in the to-be-summarized part, require extra margin
	containsSummary := false
	for _, m := range history {
		if m == nil {
			continue
		}
		if string(m.Role) == "system" && strings.HasPrefix(m.Content, summaryMarker) {
			containsSummary = true
			break
		}
	}

	// effective threshold adds hysteresis if summary present
	effThreshold := threshold
	if containsSummary {
		effThreshold = math.Min(1.0, threshold+float64(hysteresisOffset))
	}

	if float64(usage) < float64(maxTokens)*effThreshold {
		// under threshold -> no compress
		return &StrategyResult{Selected: history}, nil
	}

	// reached threshold -> perform summarize of older messages while preserving recent rounds or tokens
	keepStart := 0
	if preserveTokens > 0 {
		keepStart = findPreserveStartByTokens(history, preserveTokens)
	} else {
		keepStart = findPreserveStartByRounds(history, preserve)
	}

	toSummarize := history[:keepStart]
	preserved := history[keepStart:]

	// idempotency guard: if already summarized, skip
	if isAlreadySummarized(toSummarize) {
		return &StrategyResult{Selected: history}, nil
	}

	// respect MaxCompressionIterations
	if policy.MaxCompressionIterations != nil {
		// find existing summary iterations in history
		maxIter := 0
		for _, m := range history {
			if m == nil {
				continue
			}
			if string(m.Role) == "system" && strings.HasPrefix(m.Content, summaryMarker) {
				// try parse iter=N
				parts := strings.Split(m.Content, "iter=")
				if len(parts) >= 2 {
					rest := parts[1]
					// parse int prefix
					num := 0
					for i := 0; i < len(rest); i++ {
						if rest[i] < '0' || rest[i] > '9' {
							break
						}
						num = num*10 + int(rest[i]-'0')
					}
					if num > maxIter {
						maxIter = num
					}
				}
			}
		}
		if maxIter >= *policy.MaxCompressionIterations {
			// reached limit
			return &StrategyResult{Selected: history}, nil
		}
	}

	// perform summarization using SummarizerImpl if available
	if SummarizerImpl == nil {
		return &StrategyResult{Selected: history}, nil
	}

	parts := make([]string, 0, len(toSummarize))
	for _, m := range toSummarize {
		if m == nil {
			continue
		}
		parts = append(parts, string(m.Role)+": "+m.Content)
	}
	input := strings.Join(parts, "\n")

	summary, err := SummarizerImpl.Summarize(ctx, input, policy.SummaryTemplatePath)
	if err != nil {
		return nil, err
	}

	// determine new iteration number
	newIter := 1
	for _, m := range history {
		if m == nil {
			continue
		}
		if string(m.Role) == "system" && strings.HasPrefix(m.Content, summaryMarker) {
			// try parse iter
			parts := strings.Split(m.Content, "iter=")
			if len(parts) >= 2 {
				rest := parts[1]
				num := 0
				for i := 0; i < len(rest); i++ {
					if rest[i] < '0' || rest[i] > '9' {
						break
					}
					num = num*10 + int(rest[i]-'0')
				}
				if num+1 > newIter {
					newIter = num + 1
				}
			}
		}
	}

	// build summary message with iter metadata
	summaryMsg := &schema.Message{
		Role:    schema.RoleType("system"),
		Content: summaryMarker + " iter=" + string(rune('0'+newIter)) + "\n" + summary,
	}

	selected := make([]*schema.Message, 0, 1+len(preserved))
	selected = append(selected, summaryMsg)
	selected = append(selected, preserved...)

	res := &StrategyResult{
		Selected: selected,
		Summary: &Summary{
			Content: summary,
			Meta:    map[string]any{"triggered_by": "hybrid", "usage": usage},
			Iters:   1,
		},
	}
	return res, nil
}
