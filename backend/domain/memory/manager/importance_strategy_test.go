package memory

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

type mockImportanceScorer struct{}

func (m *mockImportanceScorer) Score(ctx context.Context, message *schema.Message, history []*schema.Message) (float32, string, error) {
	if message == nil {
		return 0.0, "nil", nil
	}
	if message.Content == "keep me" {
		return 0.9, "mock keep", nil
	}
	if message.Content == "discard me" {
		return 0.1, "mock discard", nil
	}
	return 0.5, "mock neutral", nil
}

func makeImpMsg(role, content string) *schema.Message {
	return &schema.Message{Role: schema.RoleType(role), Content: content}
}

func TestImportance_KeepHighValue(t *testing.T) {
	history := []*schema.Message{
		makeImpMsg("user", "keep me"),
		makeImpMsg("assistant", "some answer"),
	}

	ImportanceScorerImpl = &mockImportanceScorer{}
	defer func() { ImportanceScorerImpl = nil }()

	th := float32(0.8)
	policy := &bot_common.MemoryPolicy{ImportanceThreshold: &th}
	st := NewImportanceStrategy()
	res, err := st.Execute(context.Background(), history, policy, 0)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if len(res.Selected) != 1 {
		t.Fatalf("expected 1 selected message, got %d", len(res.Selected))
	}

	if res.Decisions == nil || len(res.Decisions) != 2 {
		t.Fatalf("expected 2 decisions, got %v", res.Decisions)
	}

	if !res.Decisions[0].Keep || res.Decisions[0].Score < 0.8 {
		t.Fatalf("expected first message kept with high score, got %v", res.Decisions[0])
	}
}

func TestImportance_DiscardChitchat(t *testing.T) {
	history := []*schema.Message{
		makeImpMsg("user", "hello there"),
		makeImpMsg("assistant", "haha, nice"),
	}

	ImportanceScorerImpl = nil
	th := float32(0.5)
	policy := &bot_common.MemoryPolicy{ImportanceThreshold: &th}
	st := NewImportanceStrategy()
	res, err := st.Execute(context.Background(), history, policy, 0)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if len(res.Selected) != 0 {
		t.Fatalf("expected all low-value chat to be discarded, got %d", len(res.Selected))
	}

	if res.Decisions[0].Reason != "greeting detected" {
		t.Fatalf("expected greeting reason, got %s", res.Decisions[0].Reason)
	}
}

func TestImportance_BoundaryScore(t *testing.T) {
	history := []*schema.Message{
		makeImpMsg("user", "question?"),
	}

	ImportanceScorerImpl = nil
	th := float32(0.8)
	policy := &bot_common.MemoryPolicy{ImportanceThreshold: &th}
	st := NewImportanceStrategy()
	res, err := st.Execute(context.Background(), history, policy, 0)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if len(res.Selected) != 1 {
		t.Fatalf("expected boundary score message kept, got %d", len(res.Selected))
	}

	if !res.Decisions[0].Keep {
		t.Fatalf("expected boundary message kept, got decision %#v", res.Decisions[0])
	}
}
func TestImportanceStrategy_TableDriven(t *testing.T) {
	cases := []struct {
		name          string
		history       []*schema.Message
		threshold     float32
		expectedKept  int
		useMockScorer bool
	}{
		{
			name: "default scorer keeps boundary question",
			history: []*schema.Message{
				makeImpMsg("user", "question?"),
			},
			threshold:     0.8,
			expectedKept:  1,
			useMockScorer: false,
		},
		{
			name: "mock scorer discards low score",
			history: []*schema.Message{
				makeImpMsg("user", "discard me"),
			},
			threshold:     0.5,
			expectedKept:  0,
			useMockScorer: true,
		},
		{
			name: "mock scorer keeps high score",
			history: []*schema.Message{
				makeImpMsg("user", "keep me"),
			},
			threshold:     0.8,
			expectedKept:  1,
			useMockScorer: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.useMockScorer {
				ImportanceScorerImpl = &mockImportanceScorer{}
			} else {
				ImportanceScorerImpl = nil
			}
			defer func() { ImportanceScorerImpl = nil }()

			policy := &bot_common.MemoryPolicy{ImportanceThreshold: &c.threshold}
			st := NewImportanceStrategy()
			res, err := st.Execute(context.Background(), c.history, policy, 0)
			if err != nil {
				t.Fatalf("Execute error: %v", err)
			}
			if len(res.Selected) != c.expectedKept {
				t.Fatalf("expected %d kept messages, got %d", c.expectedKept, len(res.Selected))
			}
			if res.Decisions == nil || len(res.Decisions) != len(c.history) {
				t.Fatalf("expected decisions for all messages, got %v", res.Decisions)
			}
		})
	}
}
