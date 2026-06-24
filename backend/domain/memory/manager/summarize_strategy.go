package memory

import (
"context"
"strings"

"github.com/cloudwego/eino/schema"
"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// Summarizer is an abstraction over a large-model summarization provider.
// Tests can replace SummarizerImpl with a mock.
type Summarizer interface {
Summarize(ctx context.Context, input string, templatePath *string) (string, error)
}

// SummarizerImpl is the package-level summarizer used by summarizeStrategy.
var SummarizerImpl Summarizer

const summaryMarker = "<memory_summary_v1>"

// summarizeStrategy implements summarization with idempotency and preservation of recent rounds.
type summarizeStrategy struct{}

func NewSummarizeStrategy() Strategy {
return &summarizeStrategy{}
}

func init() {
RegisterStrategy("summarize", func() Strategy { return NewSummarizeStrategy() })
}

func (s *summarizeStrategy) Execute(ctx context.Context, history []*schema.Message, policy *bot_common.MemoryPolicy, tokenBudget int) (*StrategyResult, error) {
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

keepStart := 0
if preserveTokens > 0 {
keepStart = findPreserveStartByTokens(history, preserveTokens)
} else {
keepStart = findPreserveStartByRounds(history, rounds)
}

if keepStart <= 0 {
return &StrategyResult{Selected: history}, nil
}

toSummarize := history[:keepStart]
if len(toSummarize) == 0 {
return &StrategyResult{Selected: history}, nil
}

if isAlreadySummarized(toSummarize) {
return &StrategyResult{Selected: history}, nil
}

if policy != nil && policy.MaxCompressionIterations != nil {
maxIter := 0
for _, m := range history {
if m == nil || string(m.Role) != "system" {
continue
}
if strings.HasPrefix(m.Content, summaryMarker) {
if iter := parseSummaryIteration(m.Content); iter > maxIter {
maxIter = iter
}
}
}
if maxIter >= *policy.MaxCompressionIterations {
return &StrategyResult{Selected: history}, nil
}
}

return s.createSummaryAndAssemble(ctx, toSummarize, history[keepStart:], policy)
}

func isAlreadySummarized(msgs []*schema.Message) bool {
for _, m := range msgs {
if m == nil {
continue
}
if string(m.Role) == "system" && strings.HasPrefix(m.Content, summaryMarker) {
return true
}
}
return false
}

func (s *summarizeStrategy) createSummaryAndAssemble(ctx context.Context, toSummarize []*schema.Message, preserved []*schema.Message, policy *bot_common.MemoryPolicy) (*StrategyResult, error) {
parts := make([]string, 0, len(toSummarize))
for _, m := range toSummarize {
if m == nil {
continue
}
parts = append(parts, string(m.Role)+": "+m.Content)
}
input := strings.Join(parts, "\n")

if SummarizerImpl == nil {
return &StrategyResult{Selected: append(toSummarize, preserved...)}, nil
}

var templatePath *string
if policy != nil {
templatePath = policy.SummaryTemplatePath
}

summaryText, err := SummarizerImpl.Summarize(ctx, input, templatePath)
if err != nil {
return nil, err
}

summaryMsg := &schema.Message{
Role:    schema.RoleType("system"),
Content: summaryMarker + " iter=1\n" + summaryText,
}

selected := make([]*schema.Message, 0, 1+len(preserved))
selected = append(selected, summaryMsg)
selected = append(selected, preserved...)

res := &StrategyResult{
Selected: selected,
Summary: &Summary{
Content: summaryText,
Runs:    nil,
Meta:    map[string]any{"summarized_count": len(toSummarize)},
Iters:   1,
},
}
return res, nil
}
