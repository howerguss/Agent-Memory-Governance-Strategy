package memory

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

func makeMsg(role, content string) *schema.Message {
	return &schema.Message{Role: schema.RoleType(role), Content: content}
}

func TestShortStrategy_PreserveRecentRounds_FromShortMap(t *testing.T) {
	history := []*schema.Message{
		makeMsg("user", "u1"),
		makeMsg("assistant", "a1"),
		makeMsg("user", "u2"),
		makeMsg("assistant", "a2"),
		makeMsg("user", "u3"),
		makeMsg("assistant", "a3"),
	}

	policy := &bot_common.MemoryPolicy{Short: map[string]any{"HistoryRound": 2}}
	st := NewShortStrategy()
	res, err := st.Execute(context.Background(), history, policy, 1000)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if len(res.Selected) != 4 {
		t.Fatalf("expected 4 messages (2 rounds), got %d", len(res.Selected))
	}

	if res.Selected[0].Content != "u2" {
		t.Fatalf("expected first selected to be u2, got %v", res.Selected[0].Content)
	}
}

func TestShortStrategy_PreserveRecentRounds_FromField(t *testing.T) {
	history := []*schema.Message{
		makeMsg("user", "u1"),
		makeMsg("assistant", "a1"),
		makeMsg("user", "u2"),
		makeMsg("assistant", "a2"),
		makeMsg("user", "u3"),
		makeMsg("assistant", "a3"),
	}

	policy := &bot_common.MemoryPolicy{PreserveRecentRounds: func() *int { v := 1; return &v }()}
	st := NewShortStrategy()
	res, err := st.Execute(context.Background(), history, policy, 1000)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if len(res.Selected) != 2 {
		t.Fatalf("expected 2 messages (1 round), got %d", len(res.Selected))
	}

	if res.Selected[0].Content != "u3" {
		t.Fatalf("expected first selected to be u3, got %v", res.Selected[0].Content)
	}
}
func TestShortStrategy_TableDriven(t *testing.T) {
	cases := []struct {
		name     string
		history  []*schema.Message
		policy   *bot_common.MemoryPolicy
		expected []string
	}{
		{
			name: "no policy keeps all history",
			history: []*schema.Message{
				makeMsg("user", "u1"),
				makeMsg("assistant", "a1"),
			},
			policy:   nil,
			expected: []string{"u1", "a1"},
		},
		{
			name: "preserve recent rounds field",
			history: []*schema.Message{
				makeMsg("user", "u1"),
				makeMsg("assistant", "a1"),
				makeMsg("user", "u2"),
				makeMsg("assistant", "a2"),
			},
			policy:   &bot_common.MemoryPolicy{PreserveRecentRounds: func() *int { v := 1; return &v }()},
			expected: []string{"u2", "a2"},
		},
		{
			name: "preserve recent rounds from short map",
			history: []*schema.Message{
				makeMsg("user", "u1"),
				makeMsg("assistant", "a1"),
				makeMsg("user", "u2"),
				makeMsg("assistant", "a2"),
				makeMsg("user", "u3"),
				makeMsg("assistant", "a3"),
			},
			policy:   &bot_common.MemoryPolicy{Short: map[string]any{"HistoryRound": 2}},
			expected: []string{"u2", "a2", "u3", "a3"},
		},
	}

	st := NewShortStrategy()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := st.Execute(context.Background(), c.history, c.policy, 1000)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(res.Selected) != len(c.expected) {
				t.Fatalf("%s: expected %d messages, got %d", c.name, len(c.expected), len(res.Selected))
			}
			for i, exp := range c.expected {
				if res.Selected[i].Content != exp {
					t.Fatalf("%s: expected content %s at index %d, got %s", c.name, exp, i, res.Selected[i].Content)
				}
			}
		})
	}
}
