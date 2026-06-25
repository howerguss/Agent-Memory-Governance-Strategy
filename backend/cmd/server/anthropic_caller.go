package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// DeepSeekCaller implements memory.LLMCaller using the DeepSeek API.
// DeepSeek 兼容 OpenAI 接口格式。
type DeepSeekCaller struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

func NewDeepSeekCaller(apiKey, model, baseURL string) *DeepSeekCaller {
	return &DeepSeekCaller{
		apiKey:  apiKey,
		model:   model,
		baseURL: baseURL,
		client:  &http.Client{},
	}
}

// --- OpenAI-compatible request/response structs ---

type dsRequest struct {
	Model    string      `json:"model"`
	Messages []dsMessage `json:"messages"`
}

type dsMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type dsResponse struct {
	Choices []struct {
		Message dsMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *DeepSeekCaller) Call(ctx context.Context, prompt string) (string, error) {
	reqBody := dsRequest{
		Model: c.model,
		Messages: []dsMessage{
			{Role: "user", Content: prompt},
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/v1/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var apiResp dsResponse
	if err := json.Unmarshal(raw, &apiResp); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}

	if apiResp.Error != nil {
		return "", fmt.Errorf("deepseek API error: %s", apiResp.Error.Message)
	}

	if len(apiResp.Choices) == 0 {
		return "", fmt.Errorf("empty choices in response (http status=%d)", resp.StatusCode)
	}

	return apiResp.Choices[0].Message.Content, nil
}
