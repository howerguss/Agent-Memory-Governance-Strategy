// Command server starts the memory-governed agent HTTP API.
//
// Environment variables:
//
//	PORT          — listening port (default: 8080)
//	LLM_API_KEY   — API key forwarded to the LLM provider
//	LLM_MODEL     — model identifier (default: "claude-sonnet-4-6")
//	LLM_BASE_URL  — LLM provider base URL (default: Anthropic)
package main

import (
	"log"
	"net/http"
	"os"

	apihandler "github.com/coze-dev/coze-studio/backend/api/handler"
	memory "github.com/coze-dev/coze-studio/backend/domain/memory/manager"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// ── Build LLM caller ──────────────────────────────────────────────────────
	var llmCaller memory.LLMCaller
	apiKey := os.Getenv("LLM_API_KEY")
	if apiKey != "" {
		model := os.Getenv("LLM_MODEL")
		if model == "" {
			model = "claude-sonnet-4-6"
		}
		baseURL := os.Getenv("LLM_BASE_URL")
		if baseURL == "" {
			baseURL = "https://api.anthropic.com"
		}
		llmCaller = NewDeepSeekCaller(apiKey, model, baseURL)
		log.Printf("LLM caller initialised (model=%s)", model)
	} else {
		log.Println("LLM_API_KEY not set — running in degraded mode (no summarisation/LLM scoring)")
	}

	// ── Wire global memory implementations ───────────────────────────────────
	if llmCaller != nil {
		memory.SummarizerImpl = memory.NewLLMSummarizer(llmCaller)
		memory.ImportanceScorerImpl = memory.NewLLMImportanceScorer(llmCaller)
	}

	// ── Register HTTP routes ──────────────────────────────────────────────────
	h := &apihandler.Handler{LLMCaller: llmCaller}
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	addr := ":" + port
	log.Printf("Agent Memory API listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
