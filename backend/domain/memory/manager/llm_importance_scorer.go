package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// LLMCaller abstracts the LLM call needed by LLMImportanceScorer.
// In production, wire this to your actual model provider (e.g. eino ChatModel).
// In tests, inject a mock.
type LLMCaller interface {
	// Call sends a prompt and returns the raw model response text.
	Call(ctx context.Context, prompt string) (string, error)
}

// llmScorerResponse is the JSON format we ask the model to reply with.
type llmScorerResponse struct {
	Score  float32 `json:"score"`
	Reason string  `json:"reason"`
}

// LLMImportanceScorer implements ImportanceScorer by asking a large model to score
// each message on a 0.0–1.0 scale based on its information value.
//
// Usage:
//
//	ImportanceScorerImpl = NewLLMImportanceScorer(myLLMCaller)
type LLMImportanceScorer struct {
	caller LLMCaller
}

// NewLLMImportanceScorer creates a scorer backed by the provided LLMCaller.
func NewLLMImportanceScorer(caller LLMCaller) *LLMImportanceScorer {
	return &LLMImportanceScorer{caller: caller}
}

// Score asks the LLM to rate the informational importance of `message` given
// the surrounding conversation `history`. Returns a score in [0.0, 1.0] and a
// human-readable reason string.
//
// If the LLM response cannot be parsed, the scorer falls back to the built-in
// keyword heuristic so the pipeline never breaks.
func (s *LLMImportanceScorer) Score(
	ctx context.Context,
	message *schema.Message,
	history []*schema.Message,
) (float32, string, error) {
	if message == nil {
		return 0.0, "nil message", nil
	}

	prompt := buildScoringPrompt(message, history)

	raw, err := s.caller.Call(ctx, prompt)
	if err != nil {
		// Degrade gracefully: fall back to keyword heuristic
		score, reason := defaultImportanceScore(message)
		return score, "llm_error_fallback: " + reason, nil
	}

	score, reason, parseErr := parseScoringResponse(raw)
	if parseErr != nil {
		// Degrade gracefully: fall back to keyword heuristic
		fallbackScore, fallbackReason := defaultImportanceScore(message)
		return fallbackScore, "parse_error_fallback: " + fallbackReason, nil
	}

	return score, reason, nil
}

// buildScoringPrompt constructs the prompt sent to the LLM.
// We include a brief context window (up to 6 recent messages) to give the model
// enough context without blowing the token budget.
func buildScoringPrompt(message *schema.Message, history []*schema.Message) string {
	const maxContext = 6

	// pick recent context messages, excluding the target message itself
	contextMsgs := make([]*schema.Message, 0, maxContext)
	for _, m := range history {
		if m == nil || m == message {
			continue
		}
		contextMsgs = append(contextMsgs, m)
	}
	if len(contextMsgs) > maxContext {
		contextMsgs = contextMsgs[len(contextMsgs)-maxContext:]
	}

	var sb strings.Builder
	sb.WriteString("You are evaluating a single message in a conversation for its long-term informational value.\n")
	sb.WriteString("Score it from 0.0 (no value, e.g. pure chitchat or filler) to 1.0 (critical, e.g. a key decision or constraint).\n\n")

	if len(contextMsgs) > 0 {
		sb.WriteString("Recent conversation context:\n")
		for _, m := range contextMsgs {
			sb.WriteString(fmt.Sprintf("[%s]: %s\n", m.Role, m.Content))
		}
		sb.WriteString("\n")
	}

	sb.WriteString(fmt.Sprintf("Message to score:\n[%s]: %s\n\n", message.Role, message.Content))
	sb.WriteString("Respond ONLY with a JSON object on a single line, no markdown, no explanation outside JSON.\n")
	sb.WriteString(`Format: {"score": <float 0.0-1.0>, "reason": "<one sentence>"}`)

	return sb.String()
}

// parseScoringResponse tries to decode the LLM's JSON reply.
// It is lenient: it searches for the first '{...}' block in case the model
// wraps output in prose or markdown fences.
func parseScoringResponse(raw string) (float32, string, error) {
	raw = strings.TrimSpace(raw)

	// strip markdown fences if present
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	// find first JSON object
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start < 0 || end < 0 || end <= start {
		// last resort: try to extract a bare float
		score, err := strconv.ParseFloat(raw, 32)
		if err != nil {
			return 0, "", fmt.Errorf("no JSON object found in response: %q", raw)
		}
		return clampScore(float32(score)), "parsed bare float", nil
	}

	jsonStr := raw[start : end+1]

	var resp llmScorerResponse
	if err := json.Unmarshal([]byte(jsonStr), &resp); err != nil {
		return 0, "", fmt.Errorf("json unmarshal error: %w (raw: %q)", err, jsonStr)
	}

	// score=0 时尝试从 raw JSON 里把 score 当字符串再解一次
	if resp.Score == 0 {
		var raw map[string]any
		if jsonErr := json.Unmarshal([]byte(jsonStr), &raw); jsonErr == nil {
			if v, ok := raw["score"]; ok {
				switch t := v.(type) {
				case float64:
					resp.Score = float32(t)
				case string:
					if f, err := strconv.ParseFloat(t, 32); err == nil {
						resp.Score = float32(f)
					}
				}
			}
		}
	}

	return clampScore(resp.Score), resp.Reason, nil
}

// clampScore ensures the score stays in [0.0, 1.0].
func clampScore(s float32) float32 {
	if s < 0 {
		return 0
	}
	if s > 1 {
		return 1
	}
	return s
}
