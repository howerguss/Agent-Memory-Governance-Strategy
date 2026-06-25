// Package api provides HTTP handlers for the memory-governed agent API.
//
// Endpoints:
//
//	POST /v1/bot/create  — create a draft bot with optional MemoryPolicy
//	POST /v1/bot/update  — update a draft bot's MemoryPolicy (and other fields)
//	POST /v1/chat        — send a message; memory strategy is applied before LLM call
package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/cloudwego/eino/schema"
	"github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"
	"github.com/coze-dev/coze-studio/backend/api/model/app/developer_api"
	memory "github.com/coze-dev/coze-studio/backend/domain/memory/manager"
)

// ────────────────────────────────────────────────────────────────────────────
// In-memory bot store (replaces a real database for this demo)
// ────────────────────────────────────────────────────────────────────────────

var (
	botStoreMu sync.RWMutex
	botStore         = make(map[int64]*bot_common.BotInfo)
	nextBotID  int64 = 1
)

func allocBotID() int64 {
	return atomic.AddInt64(&nextBotID, 1) - 1
}

// ────────────────────────────────────────────────────────────────────────────
// Handler
// ────────────────────────────────────────────────────────────────────────────

// Handler groups all HTTP handlers for the agent API.
type Handler struct {
	// LLMCaller used for summarisation and importance scoring.
	// Inject a real implementation before registering routes; nil is safe (degraded mode).
	LLMCaller memory.LLMCaller
}

// RegisterRoutes wires all handler methods into the provided ServeMux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/v1/bot/create", h.CreateBot)
	mux.HandleFunc("/v1/bot/update", h.UpdateBot)
	mux.HandleFunc("/v1/chat", h.Chat)
}

// ────────────────────────────────────────────────────────────────────────────
// POST /v1/bot/create
// ────────────────────────────────────────────────────────────────────────────

// CreateBot creates a draft bot.
//
// Request body: developer_api.DraftBotCreateRequest (JSON)
// Response:     developer_api.DraftBotCreateResponse (JSON)
//
// Example:
//
//	curl -X POST http://localhost:8080/v1/bot/create \
//	  -H 'Content-Type: application/json' \
//	  -d '{
//	    "space_id": 1,
//	    "name": "MyBot",
//	    "memory_policy": {
//	      "type": "hybrid",
//	      "max_context_tokens": 4096,
//	      "compression_threshold": 0.75,
//	      "preserve_recent_rounds": 3,
//	      "max_compression_iterations": 5
//	    }
//	  }'
func (h *Handler) CreateBot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req developer_api.DraftBotCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	botID := allocBotID()
	bot := &bot_common.BotInfo{
		BotId:        botID,
		Name:         req.Name,
		Description:  req.Description,
		IconUri:      req.IconURI,
		MemoryPolicy: req.MemoryPolicy,
	}

	botStoreMu.Lock()
	botStore[botID] = bot
	botStoreMu.Unlock()

	writeJSON(w, http.StatusOK, developer_api.DraftBotCreateResponse{
		Data: &developer_api.DraftBotCreateData{BotID: botID},
	})
}

// ────────────────────────────────────────────────────────────────────────────
// POST /v1/bot/update
// ────────────────────────────────────────────────────────────────────────────

// UpdateBot updates fields of an existing draft bot.
//
// Request body: developer_api.DraftBotUpdateRequest (JSON)
// Response:     developer_api.DraftBotUpdateResponse (JSON)
//
// Example:
//
//	curl -X POST http://localhost:8080/v1/bot/update \
//	  -H 'Content-Type: application/json' \
//	  -d '{
//	    "bot_id": 1,
//	    "memory_policy": {
//	      "type": "importance",
//	      "importance_threshold": 0.6
//	    }
//	  }'
func (h *Handler) UpdateBot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req developer_api.DraftBotUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	botStoreMu.Lock()
	bot, ok := botStore[req.BotID]
	if !ok {
		botStoreMu.Unlock()
		writeError(w, http.StatusNotFound, fmt.Sprintf("bot %d not found", req.BotID))
		return
	}

	hasChange := false

	if req.Name != nil {
		bot.Name = *req.Name
		hasChange = true
	}
	if req.Description != nil {
		bot.Description = *req.Description
		hasChange = true
	}
	if req.IconURI != nil {
		bot.IconUri = *req.IconURI
		hasChange = true
	}
	if req.MemoryPolicy != nil {
		bot.MemoryPolicy = req.MemoryPolicy
		hasChange = true
	}

	botStoreMu.Unlock()

	writeJSON(w, http.StatusOK, developer_api.DraftBotUpdateResponse{
		Data: &developer_api.DraftBotUpdateData{HasChange: hasChange},
	})
}

// ────────────────────────────────────────────────────────────────────────────
// POST /v1/chat  — BotMode_ChatMode pipeline integration
// ────────────────────────────────────────────────────────────────────────────

// ChatRequest is the payload for a /v1/chat call.
type ChatRequest struct {
	// BotID identifies which bot (and therefore which MemoryPolicy) to use.
	BotID int64 `json:"bot_id"`

	// History is the full raw conversation so far, in chronological order.
	// Each entry has "role" ("user"|"assistant"|"system") and "content".
	History []MessageDTO `json:"history"`

	// TokenBudget caps the total tokens passed to the LLM.
	// 0 means no enforced cap (strategies use MaxContextTokens from policy instead).
	TokenBudget int `json:"token_budget,omitempty"`
}

// MessageDTO is a wire-safe representation of schema.Message.
type MessageDTO struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatResponse is returned by /v1/chat.
type ChatResponse struct {
	// FinalContext is the trimmed/compressed history that would be sent to the LLM.
	FinalContext []MessageDTO `json:"final_context"`

	// StrategyApplied is the name of the strategy that was executed.
	StrategyApplied string `json:"strategy_applied"`

	// Summary is non-nil when the strategy produced a compression summary.
	Summary *SummaryDTO `json:"summary,omitempty"`

	// Decisions contains per-message scoring details for the importance strategy.
	Decisions []*memory.ImportanceDecision `json:"decisions,omitempty"`

	// TokenEstimate is the rough token count of FinalContext (len of content chars).
	TokenEstimate int `json:"token_estimate"`
}

// SummaryDTO is the wire representation of memory.Summary.
type SummaryDTO struct {
	Content string         `json:"content"`
	Iters   int            `json:"iterations"`
	Meta    map[string]any `json:"meta,omitempty"`
}

// Chat is the core BotMode_ChatMode pipeline endpoint.
// It:
//  1. Looks up the bot's MemoryPolicy.
//  2. Converts the incoming MessageDTO history into schema.Message slice.
//  3. Calls memory.BuildChatContextForPolicy — applying the configured strategy.
//  4. Returns the trimmed/summarised context that would be forwarded to the LLM.
//
// In a real system, step 4 would instead call the LLM with the resulting context.
// We return it here so the behaviour is directly observable and testable.
//
// Example:
//
//	curl -X POST http://localhost:8080/v1/chat \
//	  -H 'Content-Type: application/json' \
//	  -d '{
//	    "bot_id": 1,
//	    "token_budget": 2048,
//	    "history": [
//	      {"role": "user",      "content": "What is our project deadline?"},
//	      {"role": "assistant", "content": "It is end of Q3."},
//	      {"role": "user",      "content": "OK, thanks lol"},
//	      {"role": "assistant", "content": "Sure!"},
//	      {"role": "user",      "content": "Remind me of the deadline again?"}
//	    ]
//	  }'
func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	// ── 1. Look up the bot's memory policy ───────────────────────────────────
	botStoreMu.RLock()
	bot, ok := botStore[req.BotID]
	botStoreMu.RUnlock()

	var policy *bot_common.MemoryPolicy
	if ok {
		policy = bot.MemoryPolicy
	}
	// nil policy is fine; memory.BuildChatContextForPolicy handles it (returns history as-is)

	// ── 2. Wire LLM implementations (idempotent; no-op if already set) ───────
	//
	// In production you would inject these once at server startup.
	// Here we wire them lazily so the handler remains self-contained.
	if h.LLMCaller != nil {
		if memory.SummarizerImpl == nil {
			memory.SummarizerImpl = memory.NewLLMSummarizer(h.LLMCaller)
		}
		if memory.ImportanceScorerImpl == nil {
			memory.ImportanceScorerImpl = memory.NewLLMImportanceScorer(h.LLMCaller)
		}
	}

	// ── 3. Convert DTO → schema.Message ──────────────────────────────────────
	history := make([]*schema.Message, 0, len(req.History))
	for _, dto := range req.History {
		history = append(history, &schema.Message{
			Role:    schema.RoleType(dto.Role),
			Content: dto.Content,
		})
	}

	// ── 4. Apply memory strategy (ChatMode pipeline integration point) ────────
	finalContext, result, err := memory.BuildChatContextForPolicy(r.Context(), history, policy, req.TokenBudget)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "memory strategy error: "+err.Error())
		return
	}

	// ── 5. Build response ─────────────────────────────────────────────────────
	outMsgs := make([]MessageDTO, 0, len(finalContext))
	tokenEst := 0
	for _, m := range finalContext {
		if m == nil {
			continue
		}
		outMsgs = append(outMsgs, MessageDTO{Role: string(m.Role), Content: m.Content})
		tokenEst += len(m.Content)
	}

	resp := ChatResponse{
		FinalContext:    outMsgs,
		StrategyApplied: memory.ResolveStrategyType(policy),
		TokenEstimate:   tokenEst,
	}

	if result != nil {
		if result.Summary != nil {
			resp.Summary = &SummaryDTO{
				Content: result.Summary.Content,
				Iters:   result.Summary.Iters,
				Meta:    result.Summary.Meta,
			}
		}
		if len(result.Decisions) > 0 {
			resp.Decisions = result.Decisions
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// ────────────────────────────────────────────────────────────────────────────
// Helpers
// ────────────────────────────────────────────────────────────────────────────

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}
