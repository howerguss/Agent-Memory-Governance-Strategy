package memory

import (
	"context"
	"fmt"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// mockLLMCaller returns a fixed JSON response for testing.
type mockLLMCaller struct {
	response string
	err      error
}

func (m *mockLLMCaller) Call(_ context.Context, _ string) (string, error) {
	return m.response, m.err
}

func TestLLMImportanceScorer_ParsesValidJSON(t *testing.T) {
	caller := &mockLLMCaller{response: `{"score": 0.9, "reason": "critical decision"}`}
	scorer := NewLLMImportanceScorer(caller)

	msg := &schema.Message{Role: "user", Content: "Deadline is end of Q3"}
	score, reason, err := scorer.Score(context.Background(), msg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score != 0.9 {
		t.Fatalf("expected score 0.9, got %f", score)
	}
	if reason != "critical decision" {
		t.Fatalf("expected reason 'critical decision', got %q", reason)
	}
}

func TestLLMImportanceScorer_FallsBackOnBadJSON(t *testing.T) {
	caller := &mockLLMCaller{response: "sorry, I cannot score this"}
	scorer := NewLLMImportanceScorer(caller)

	// "error in prod!" → keyword heuristic gives 0.95
	msg := &schema.Message{Role: "user", Content: "error in prod!"}
	score, _, err := scorer.Score(context.Background(), msg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score < 0.5 {
		t.Fatalf("expected high fallback score for error keyword, got %f", score)
	}
}

func TestLLMImportanceScorer_FallsBackOnLLMError(t *testing.T) {
	caller := &mockLLMCaller{err: fmt.Errorf("timeout")}
	scorer := NewLLMImportanceScorer(caller)

	msg := &schema.Message{Role: "user", Content: "thanks lol"}
	score, reason, err := scorer.Score(context.Background(), msg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// "lol" → chitchat → keyword score 0.2
	if score > 0.5 {
		t.Fatalf("expected low fallback score for chitchat, got %f", score)
	}
	t.Logf("score=%f reason=%s", score, reason)
}

func TestLLMImportanceScorer_ClampScore(t *testing.T) {
	tests := []struct {
		raw     string
		wantMin float32
		wantMax float32
	}{
		{`{"score": 1.5, "reason": "over"}`, 1.0, 1.0},
		{`{"score": -0.3, "reason": "under"}`, 0.0, 0.0},
		{`{"score": 0.5, "reason": "ok"}`, 0.5, 0.5},
	}

	for _, tc := range tests {
		caller := &mockLLMCaller{response: tc.raw}
		scorer := NewLLMImportanceScorer(caller)
		msg := &schema.Message{Role: "user", Content: "test"}
		score, _, err := scorer.Score(context.Background(), msg, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if score < tc.wantMin || score > tc.wantMax {
			t.Fatalf("expected score in [%f, %f], got %f", tc.wantMin, tc.wantMax, score)
		}
	}
}

func TestLLMImportanceScorer_MarkdownFenceStripped(t *testing.T) {
	caller := &mockLLMCaller{response: "```json\n{\"score\": 0.7, \"reason\": \"relevant\"}\n```"}
	scorer := NewLLMImportanceScorer(caller)
	msg := &schema.Message{Role: "user", Content: "test"}
	score, _, err := scorer.Score(context.Background(), msg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score != 0.7 {
		t.Fatalf("expected 0.7, got %f", score)
	}
}

func TestLLMImportanceScorer_NilMessage(t *testing.T) {
	caller := &mockLLMCaller{response: `{"score":0.5,"reason":"ok"}`}
	scorer := NewLLMImportanceScorer(caller)
	score, _, err := scorer.Score(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score != 0.0 {
		t.Fatalf("expected 0.0 for nil message, got %f", score)
	}
}
