package memory

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
)

func TestApplyMemoryPolicy_DefaultsToShort(t *testing.T) {
	history := []*schema.Message{
		{Role: schema.RoleType("user"), Content: "hello"},
	}

	res, err := ApplyMemoryPolicy(context.Background(), history, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(res.Selected) != len(history) {
		t.Fatalf("expected history unchanged, got %d messages", len(res.Selected))
	}
}

func TestResolveStrategyType_FallsBackToShort(t *testing.T) {
	policy := &bot_common.MemoryPolicy{}
	strategy := ResolveStrategyType(policy)
	if strategy != bot_common.MemoryPolicyTypeShort {
		t.Fatalf("expected short fallback, got %s", strategy)
	}
}
func TestBuildChatContextForPolicy_ReturnsSelectedContext(t *testing.T) {
	history := []*schema.Message{
		{Role: schema.RoleType("user"), Content: "u1"},
		{Role: schema.RoleType("assistant"), Content: "a1"},
		{Role: schema.RoleType("user"), Content: "u2"},
		{Role: schema.RoleType("assistant"), Content: "a2"},
	}

	selected, result, err := BuildChatContextForPolicy(context.Background(), history, &bot_common.MemoryPolicy{Type: bot_common.MemoryPolicyTypeShort, PreserveRecentRounds: func() *int { v := 1; return &v }()}, 1000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(selected) != 2 {
		t.Fatalf("expected 2 selected messages, got %d", len(selected))
	}
	if result == nil || result.Selected == nil {
		t.Fatal("expected non-nil strategy result")
	}
	if selected[0].Content != "u2" {
		t.Fatalf("expected most recent round to be preserved, got %s", selected[0].Content)
	}
}
