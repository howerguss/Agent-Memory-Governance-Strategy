package memory

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

// helper
func makeHybridMsg(role, content string) *schema.Message {
	return &schema.Message{Role: schema.RoleType(role), Content: content}
}

// mock summarizer for hybrid tests
type mockSummarizer2 struct {
	calls int
}

func (m *mockSummarizer2) Summarize(ctx context.Context, input string, templatePath *string) (string, error) {
	m.calls++
	return "HYBRID_SUMMARY", nil
}

func TestHybrid_TriggersOnThreshold(t *testing.T) {
	history := []*schema.Message{}
	// create many messages to exceed token budget
	for i := 0; i < 10; i++ {
		history = append(history, makeHybridMsg("user", "longmessagecontent"))
		history = append(history, makeHybridMsg("assistant", "reply"))
	}

	m := &mockSummarizer2{}
	SummarizerImpl = m
	defer func() { SummarizerImpl = nil }()

	maxTokens := 50
	th := float32(0.5)
	preserve := 2
	policy := &bot_common.MemoryPolicy{MaxContextTokens: &maxTokens, CompressionThreshold: &th, PreserveRecentRounds: &preserve}

	st := NewHybridStrategy()
	res, err := st.Execute(context.Background(), history, policy, 0)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if m.calls != 1 {
		t.Fatalf("expected summarizer called once, got %d", m.calls)
	}

	// result should have 1 summary + preserved 2 rounds (4 messages)
	if len(res.Selected) != 1+4 {
		t.Fatalf("expected %d msgs, got %d", 1+4, len(res.Selected))
	}
}

func TestHybrid_Hysteresis_PreventsRepeat(t *testing.T) {
	history := []*schema.Message{}
	for i := 0; i < 6; i++ {
		history = append(history, makeHybridMsg("user", "xxxxxx"))
		history = append(history, makeHybridMsg("assistant", "r"))
	}

	m := &mockSummarizer2{}
	SummarizerImpl = m
	defer func() { SummarizerImpl = nil }()

	maxTokens := 60
	th := float32(0.5)
	preserve := 1
	policy := &bot_common.MemoryPolicy{MaxContextTokens: &maxTokens, CompressionThreshold: &th, PreserveRecentRounds: &preserve}

	st := NewHybridStrategy()
	res1, err := st.Execute(context.Background(), history, policy, 0)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if m.calls != 1 {
		t.Fatalf("expected first call, got %d", m.calls)
	}

	// simulate next round where tokens still borderline; feed back result.Selected as history
	resHistory := make([]*schema.Message, 0, len(res1.Selected))
	resHistory = append(resHistory, res1.Selected...)

	res2, err := st.Execute(context.Background(), resHistory, policy, 0)
	if err != nil {
		t.Fatalf("Execute error on repeat: %v", err)
	}
	// should not call summarizer again due to hysteresis
	if m.calls != 1 {
		t.Fatalf("expected no new summarize call on repeat, got %d", m.calls)
	}

	// ensure preserved last original round still present
	if res2.Selected[len(res2.Selected)-1].Content != "r" {
		t.Fatalf("expected last preserved content 'r', got %v", res2.Selected[len(res2.Selected)-1].Content)
	}
}
func TestHybridStrategy_TableDriven_Threshold(t *testing.T) {
	cases := []struct {
		name            string
		history         []*schema.Message
		maxTokens       int
		threshold       float32
		preserve        int
		expectSummarize bool
	}{
		{
			name: "below threshold no summarize",
			history: []*schema.Message{
				makeHybridMsg("user", "short"),
				makeHybridMsg("assistant", "reply"),
			},
			maxTokens:       100,
			threshold:       0.5,
			preserve:        1,
			expectSummarize: false,
		},
		{
			name: "above threshold summarizes history",
			history: func() []*schema.Message {
				msgs := make([]*schema.Message, 0)
				for i := 0; i < 5; i++ {
					msgs = append(msgs, makeHybridMsg("user", "longmessagecontent"))
					msgs = append(msgs, makeHybridMsg("assistant", "reply"))
				}
				return msgs
			}(),
			maxTokens:       50,
			threshold:       0.4,
			preserve:        2,
			expectSummarize: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &mockSummarizer2{}
			SummarizerImpl = m
			defer func() { SummarizerImpl = nil }()

			policy := &bot_common.MemoryPolicy{MaxContextTokens: &c.maxTokens, CompressionThreshold: &c.threshold, PreserveRecentRounds: &c.preserve}
			st := NewHybridStrategy()
			res, err := st.Execute(context.Background(), c.history, policy, 0)
			if err != nil {
				t.Fatalf("Execute error: %v", err)
			}
			if c.expectSummarize {
				if m.calls != 1 {
					t.Fatalf("expected summarizer to be called once, got %d", m.calls)
				}
				if len(res.Selected) != 1+c.preserve*2 {
					t.Fatalf("expected summarized result length %d, got %d", 1+c.preserve*2, len(res.Selected))
				}
			} else {
				if m.calls != 0 {
					t.Fatalf("expected no summarizer call, got %d", m.calls)
				}
				if len(res.Selected) != len(c.history) {
					t.Fatalf("expected history unchanged, got %d", len(res.Selected))
				}
			}
		})
	}
}
