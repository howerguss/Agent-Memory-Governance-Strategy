package memory

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// mock summarizer
type mockSummarizer struct {
	calls int
}

func (m *mockSummarizer) Summarize(ctx context.Context, input string, templatePath *string) (string, error) {
	m.calls++
	return "MOCK_SUMMARY", nil
}

func makeSchemaMsg(role, content string) *schema.Message {
	return &schema.Message{Role: schema.RoleType(role), Content: content}
}

func TestSummarizeStrategy_FirstCompressAndIdempotent(t *testing.T) {
	// prepare history: 3 rounds
	history := []*schema.Message{
		makeSchemaMsg("user", "u1"),
		makeSchemaMsg("assistant", "a1"),
		makeSchemaMsg("user", "u2"),
		makeSchemaMsg("assistant", "a2"),
		makeSchemaMsg("user", "u3"),
		makeSchemaMsg("assistant", "a3"),
	}

	// inject mock summarizer
	m := &mockSummarizer{}
	SummarizerImpl = m
	defer func() { SummarizerImpl = nil }()

	policy := &bot_common.MemoryPolicy{PreserveRecentRounds: func() *int { v := 1; return &v }(), SummaryTemplatePath: nil}
	st := NewSummarizeStrategy()
	res, err := st.Execute(context.Background(), history, policy, 2000)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	// mock should be called once
	if m.calls != 1 {
		t.Fatalf("expected summarizer to be called once, got %d", m.calls)
	}

	// result should include summary message + preserved last round (2 messages)
	if len(res.Selected) != 3 {
		t.Fatalf("expected 3 messages (summary + 2 preserved), got %d", len(res.Selected))
	}

	if string(res.Selected[0].Role) != "system" {
		t.Fatalf("expected first message role system, got %v", res.Selected[0].Role)
	}

	// now simulate repeated compression: history already contains summary
	repeatHistory := make([]*schema.Message, 0, len(res.Selected))
	repeatHistory = append(repeatHistory, res.Selected...)

	res2, err := st.Execute(context.Background(), repeatHistory, policy, 2000)
	if err != nil {
		t.Fatalf("Execute error on repeat: %v", err)
	}

	// summarizer should not be called again
	if m.calls != 1 {
		t.Fatalf("expected summarizer to be called only once after repeat, got %d", m.calls)
	}

	// result should not contain duplicate summary at front
	if len(res2.Selected) != len(repeatHistory) {
		t.Fatalf("expected no new messages added on repeat, expected %d got %d", len(repeatHistory), len(res2.Selected))
	}

	// ensure preserved last round still present
	if res2.Selected[len(res2.Selected)-1].Content != "a3" {
		t.Fatalf("expected last preserved message to be a3, got %v", res2.Selected[len(res2.Selected)-1].Content)
	}
}
func TestSummarizeStrategy_TableDriven_Idempotency(t *testing.T) {
	cases := []struct {
		name           string
		history        []*schema.Message
		preserveRounds int
		expectSummary  bool
		expectCalls    int
	}{
		{
			name: "first summarize preserves last round",
			history: []*schema.Message{
				makeSchemaMsg("user", "u1"),
				makeSchemaMsg("assistant", "a1"),
				makeSchemaMsg("user", "u2"),
				makeSchemaMsg("assistant", "a2"),
				makeSchemaMsg("user", "u3"),
				makeSchemaMsg("assistant", "a3"),
			},
			preserveRounds: 1,
			expectSummary:  true,
			expectCalls:    1,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &mockSummarizer{}
			SummarizerImpl = m
			defer func() { SummarizerImpl = nil }()

			policy := &bot_common.MemoryPolicy{PreserveRecentRounds: func() *int { v := c.preserveRounds; return &v }(), SummaryTemplatePath: nil}
			st := NewSummarizeStrategy()
			res, err := st.Execute(context.Background(), c.history, policy, 2000)
			if err != nil {
				t.Fatalf("Execute error: %v", err)
			}
			if c.expectSummary && (res.Summary == nil || len(res.Selected) != 1+c.preserveRounds*2) {
				t.Fatalf("expected compressed summary and preserved messages, got %v", res.Selected)
			}
			if m.calls != c.expectCalls {
				t.Fatalf("expected summarizer calls %d, got %d", c.expectCalls, m.calls)
			}

			// Re-run to verify idempotency
			res2, err := st.Execute(context.Background(), res.Selected, policy, 2000)
			if err != nil {
				t.Fatalf("Execute error on repeat: %v", err)
			}
			if m.calls != c.expectCalls {
				t.Fatalf("expected no additional summarizer calls on repeat, got %d", m.calls)
			}
			if len(res2.Selected) != len(res.Selected) {
				t.Fatalf("expected repeat to return same count, got %d", len(res2.Selected))
			}
		})
	}
}
