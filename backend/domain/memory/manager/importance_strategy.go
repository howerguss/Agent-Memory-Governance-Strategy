package memory

import (
	"context"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// ImportanceScorer provides a hook for LLM or custom scoring of individual messages.
type ImportanceScorer interface {
	Score(ctx context.Context, message *schema.Message, history []*schema.Message) (float32, string, error)
}

// ImportanceScorerImpl may be injected by runtime or tests.
var ImportanceScorerImpl ImportanceScorer

// ImportanceDecision records the score and decision for one message.
type ImportanceDecision struct {
	Index  int     `json:"index,omitempty"`
	Role   string  `json:"role,omitempty"`
	Text   string  `json:"text,omitempty"`
	Score  float32 `json:"score,omitempty"`
	Keep   bool    `json:"keep,omitempty"`
	Reason string  `json:"reason,omitempty"`
}

func defaultImportanceScore(message *schema.Message) (float32, string) {
	if message == nil {
		return 0.0, "nil message"
	}
	content := strings.ToLower(message.Content)
	role := string(message.Role)

	if role == "tool" {
		return 0.85, "tool output preserved"
	}

	if role == "system" {
		return 0.75, "system message preserved"
	}

	if strings.Contains(content, "urgent") || strings.Contains(content, "important") || strings.Contains(content, "need") || strings.Contains(content, "error") || strings.Contains(content, "problem") {
		return 0.95, "high-priority keyword"
	}

	if strings.Contains(content, "?") {
		return 0.8, "question detected"
	}

	if strings.Contains(content, "thanks") || strings.Contains(content, "thank you") || strings.Contains(content, "lol") || strings.Contains(content, "haha") {
		return 0.2, "chitchat detected"
	}

	if strings.Contains(content, "hello") || strings.Contains(content, "hi") || strings.Contains(content, "hey") {
		return 0.25, "greeting detected"
	}

	if role == "assistant" {
		return 0.65, "assistant response"
	}

	return 0.5, "default user message"
}

// importanceStrategy filters history based on importance score.
type importanceStrategy struct{}

func NewImportanceStrategy() Strategy {
	return &importanceStrategy{}
}

func init() {
	RegisterStrategy("importance", func() Strategy { return NewImportanceStrategy() })
}

func (s *importanceStrategy) Execute(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error) {
	if history == nil || len(history) == 0 {
		return &StrategyResult{Selected: history}, nil
	}

	threshold := float32(0.5)
	if policy != nil && policy.ImportanceThreshold != nil {
		threshold = *policy.ImportanceThreshold
	}

	selected := make([]*schema.Message, 0, len(history))
	decisions := make([]*ImportanceDecision, 0, len(history))

	for idx, msg := range history {
		score := float32(-1)
		reason := ""
		if ImportanceScorerImpl != nil {
			s, r, err := ImportanceScorerImpl.Score(ctx, msg, history)
			if err != nil {
				return nil, err
			}
			score = s
			reason = r
		} else {
			score, reason = defaultImportanceScore(msg)
		}

		keep := score >= threshold
		if keep {
			selected = append(selected, msg)
		}

		decisions = append(decisions, &ImportanceDecision{
			Index:  idx,
			Role:   string(msg.Role),
			Text:   msg.Content,
			Score:  score,
			Keep:   keep,
			Reason: reason,
		})
	}

	return &StrategyResult{
		Selected:  selected,
		Decisions: decisions,
		Meta: map[string]any{
			"threshold": threshold,
			"selected":  len(selected),
			"discarded": len(history) - len(selected),
		},
	}, nil
}
