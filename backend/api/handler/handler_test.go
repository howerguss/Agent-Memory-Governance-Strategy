package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	apihandler "github.com/coze-dev/coze-studio/backend/api/handler"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
	"github.com/coze-dev/coze-studio/backend/api/model/app/developer_api"
)

// ── helpers ──────────────────────────────────────────────────────────────────

func newHandler() *apihandler.Handler {
	return &apihandler.Handler{} // no LLMCaller → degraded mode
}

func postJSON(t *testing.T, h *apihandler.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	mux.ServeHTTP(rr, req)
	return rr
}

// ── CreateBot tests ───────────────────────────────────────────────────────────

func TestCreateBot_Basic(t *testing.T) {
	h := newHandler()
	rr := postJSON(t, h, "/v1/bot/create", developer_api.DraftBotCreateRequest{
		SpaceID: 1,
		Name:    "TestBot",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body)
	}

	var resp developer_api.DraftBotCreateResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Data == nil || resp.Data.BotID <= 0 {
		t.Fatalf("expected positive bot_id, got %v", resp.Data)
	}
}

func TestCreateBot_WithMemoryPolicy(t *testing.T) {
	h := newHandler()
	maxTokens := 4096
	threshold := float32(0.75)
	preserve := 3
	iters := 5

	rr := postJSON(t, h, "/v1/bot/create", developer_api.DraftBotCreateRequest{
		SpaceID: 1,
		Name:    "HybridBot",
		MemoryPolicy: &bot_common.MemoryPolicy{
			Type:                     "hybrid",
			MaxContextTokens:         &maxTokens,
			CompressionThreshold:     &threshold,
			PreserveRecentRounds:     &preserve,
			MaxCompressionIterations: &iters,
		},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body)
	}
}

func TestCreateBot_MissingName(t *testing.T) {
	h := newHandler()
	rr := postJSON(t, h, "/v1/bot/create", developer_api.DraftBotCreateRequest{SpaceID: 1})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

// ── UpdateBot tests ───────────────────────────────────────────────────────────

func TestUpdateBot_ChangeMemoryPolicy(t *testing.T) {
	h := newHandler()

	// create first
	cr := postJSON(t, h, "/v1/bot/create", developer_api.DraftBotCreateRequest{Name: "Bot"})
	var createResp developer_api.DraftBotCreateResponse
	_ = json.Unmarshal(cr.Body.Bytes(), &createResp)
	botID := createResp.Data.BotID

	// update memory policy
	impThreshold := float32(0.6)
	rr := postJSON(t, h, "/v1/bot/update", developer_api.DraftBotUpdateRequest{
		BotID: botID,
		MemoryPolicy: &bot_common.MemoryPolicy{
			Type:                "importance",
			ImportanceThreshold: &impThreshold,
		},
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body)
	}

	var resp developer_api.DraftBotUpdateResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp.Data == nil || !resp.Data.HasChange {
		t.Fatalf("expected has_change=true, got %v", resp.Data)
	}
}

func TestUpdateBot_NotFound(t *testing.T) {
	h := newHandler()
	rr := postJSON(t, h, "/v1/bot/update", developer_api.DraftBotUpdateRequest{BotID: 99999})
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

// ── Chat pipeline tests ───────────────────────────────────────────────────────

func TestChat_ShortStrategy_TrimsHistory(t *testing.T) {
	h := newHandler()

	// create bot with short strategy, preserve 1 round
	rounds := 1
	cr := postJSON(t, h, "/v1/bot/create", developer_api.DraftBotCreateRequest{
		Name: "ShortBot",
		MemoryPolicy: &bot_common.MemoryPolicy{
			Type:                 "short",
			PreserveRecentRounds: &rounds,
		},
	})
	var createResp developer_api.DraftBotCreateResponse
	_ = json.Unmarshal(cr.Body.Bytes(), &createResp)

	rr := postJSON(t, h, "/v1/chat", apihandler.ChatRequest{
		BotID: createResp.Data.BotID,
		History: []apihandler.MessageDTO{
			{Role: "user", Content: "first question"},
			{Role: "assistant", Content: "first answer"},
			{Role: "user", Content: "second question"},
			{Role: "assistant", Content: "second answer"},
			{Role: "user", Content: "third question"},
			{Role: "assistant", Content: "third answer"},
		},
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body)
	}

	var resp apihandler.ChatResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)

	// 1 round = 2 messages (user + assistant)
	if len(resp.FinalContext) != 2 {
		t.Fatalf("expected 2 messages in final context, got %d", len(resp.FinalContext))
	}
	if resp.FinalContext[0].Content != "third question" {
		t.Fatalf("expected most recent round preserved, got: %s", resp.FinalContext[0].Content)
	}
	if resp.StrategyApplied != "short" {
		t.Fatalf("expected strategy_applied=short, got %s", resp.StrategyApplied)
	}
}

func TestChat_ImportanceStrategy_FiltersLowValue(t *testing.T) {
	h := newHandler()

	// no LLMCaller → default keyword scorer is used
	threshold := float32(0.5)
	cr := postJSON(t, h, "/v1/bot/create", developer_api.DraftBotCreateRequest{
		Name: "ImpBot",
		MemoryPolicy: &bot_common.MemoryPolicy{
			Type:                "importance",
			ImportanceThreshold: &threshold,
		},
	})
	var createResp developer_api.DraftBotCreateResponse
	_ = json.Unmarshal(cr.Body.Bytes(), &createResp)

	rr := postJSON(t, h, "/v1/chat", apihandler.ChatRequest{
		BotID: createResp.Data.BotID,
		History: []apihandler.MessageDTO{
			{Role: "user", Content: "hello"},          // score ~0.25, dropped
			{Role: "assistant", Content: "hi there"},  // score ~0.65, kept (assistant)
			{Role: "user", Content: "error in prod!"}, // score ~0.95 (error keyword), kept
		},
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body)
	}

	var resp apihandler.ChatResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)

	if resp.Decisions == nil {
		t.Fatal("expected decisions to be populated for importance strategy")
	}
	// "hello" should be dropped (score 0.25 < threshold 0.5)
	if resp.Decisions[0].Keep {
		t.Fatalf("expected 'hello' to be discarded, got keep=true")
	}
}

func TestChat_UnknownBot_UsesDefaultStrategy(t *testing.T) {
	h := newHandler()
	rr := postJSON(t, h, "/v1/chat", apihandler.ChatRequest{
		BotID: 99999, // doesn't exist
		History: []apihandler.MessageDTO{
			{Role: "user", Content: "hello"},
		},
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 (nil policy → pass-through), got %d", rr.Code)
	}

	var resp apihandler.ChatResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if len(resp.FinalContext) != 1 {
		t.Fatalf("expected history pass-through, got %d messages", len(resp.FinalContext))
	}
}

func TestChat_MethodNotAllowed(t *testing.T) {
	h := newHandler()
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/v1/chat", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rr.Code)
	}
}
