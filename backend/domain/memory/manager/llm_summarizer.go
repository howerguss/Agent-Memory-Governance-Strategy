package memory

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// LLMSummarizer implements Summarizer using a LLMCaller.
//
// Usage:
//
//	SummarizerImpl = NewLLMSummarizer(myLLMCaller)
type LLMSummarizer struct {
	caller LLMCaller
}

// NewLLMSummarizer creates a Summarizer backed by the provided LLMCaller.
func NewLLMSummarizer(caller LLMCaller) *LLMSummarizer {
	return &LLMSummarizer{caller: caller}
}

// Summarize sends `input` (a formatted conversation transcript) to the LLM and
// returns a condensed summary string.
//
// If templatePath is provided and the file exists, its contents are used as the
// system-level summarization instruction; otherwise a sensible default is used.
func (s *LLMSummarizer) Summarize(ctx context.Context, input string, templatePath *string) (string, error) {
	instruction := defaultSummaryInstruction
	if templatePath != nil && *templatePath != "" {
		data, err := os.ReadFile(*templatePath)
		if err == nil {
			instruction = strings.TrimSpace(string(data))
		}
		// if file read fails, we silently fall back to the default instruction
	}

	prompt := fmt.Sprintf("%s\n\nConversation to summarize:\n%s\n\nSummary:", instruction, input)

	summary, err := s.caller.Call(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("llm summarizer call failed: %w", err)
	}

	return strings.TrimSpace(summary), nil
}

// defaultSummaryInstruction is the fallback prompt template.
const defaultSummaryInstruction = `You are a conversation summarizer. Your task is to produce a concise yet information-dense summary of the conversation below.

Rules:
- Preserve all key decisions, constraints, user preferences, and factual conclusions.
- Omit greetings, filler messages, and repetitive exchanges.
- Write in third-person neutral style.
- Output only the summary text, no preamble or explanation.`
