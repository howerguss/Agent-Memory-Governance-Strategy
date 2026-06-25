package memory

import (
	"context"
	"math"
	"strconv"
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
	maxIter := 0
	for _, m := range history {
		if m == nil {
			continue
		}
		if string(m.Role) == "system" && strings.HasPrefix(m.Content, summaryMarker) {
			if iter := parseSummaryIteration(m.Content); iter > maxIter {
				maxIter = iter
			}
		}
	}

	if policy.MaxCompressionIterations != nil && maxIter >= *policy.MaxCompressionIterations {
		// reached compression limit
		return &StrategyResult{Selected: history}, nil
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

	// BUG FIX: use strconv.Itoa instead of string(rune('0'+newIter))
	// The old code broke for newIter >= 10 (e.g. rune('0'+10) == ':')
	newIter := maxIter + 1
	summaryMsg := &schema.Message{
		Role:    schema.RoleType("system"),
		Content: summaryMarker + " iter=" + strconv.Itoa(newIter) + "\n" + summary,
	}

	selected := make([]*schema.Message, 0, 1+len(preserved))
	selected = append(selected, summaryMsg)
	selected = append(selected, preserved...)

	res := &StrategyResult{
		Selected: selected,
		Summary: &Summary{
			Content: summary,
			Meta:    map[string]any{"triggered_by": "hybrid", "usage": usage},
			Iters:   newIter,
		},
	}
	return res, nil
}
