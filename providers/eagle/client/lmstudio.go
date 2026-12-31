package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// LMClient talks to one LM Studio Local REST API v1 server.
type LMClient struct {
	BaseURL        string
	Token          string
	RequestTimeout time.Duration
	HTTPClient     *http.Client
}

// LMModel describes one model returned by GET /api/v1/models.
type LMModel struct {
	Key              string            `json:"key"`
	MaxContextLength int               `json:"max_context_length"`
	LoadedInstances  []LMModelInstance `json:"loaded_instances"`
	Capabilities     *LMCapabilities   `json:"capabilities"`
	HasVisionAdapter *bool             `json:"has_vision_adapter"`
}

// LMModelInstance describes one loaded model instance in LM Studio.
type LMModelInstance struct {
	ID     string `json:"id"`
	Config struct {
		ContextLength int `json:"context_length"`
	} `json:"config"`
}

// LMCapabilities describes model vision and reasoning options.
type LMCapabilities struct {
	Vision    bool         `json:"vision"`
	Reasoning *LMReasoning `json:"reasoning"`
}

// LMReasoning lists the reasoning effort values accepted by one model.
type LMReasoning struct {
	AllowedOptions []string `json:"allowed_options"`
	Default        string   `json:"default"`
}

// ChatRequest carries one stateless single-image description request.
type ChatRequest struct {
	Model           string
	SystemPrompt    string
	UserPrompt      string
	DataURL         string
	Reasoning       string
	Temperature     float64
	MaxOutputTokens int
}

// ChatResult holds the cleaned visible description and token telemetry.
type ChatResult struct {
	Description           string
	InputTokens           int
	TotalOutputTokens     int
	ReasoningOutputTokens int
}

func (c *LMClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

func (c *LMClient) setHeaders(req *http.Request, jsonBody bool) {
	if jsonBody {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

// ListModels queries GET /api/v1/models.
func (c *LMClient) ListModels(ctx context.Context) ([]LMModel, error) {
	reqCtx := ctx
	cancel := func() {}
	if c.RequestTimeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, c.RequestTimeout)
	}
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+"/api/v1/models", nil)
	if err != nil {
		return nil, &LMUnreachableError{URL: c.BaseURL, Detail: err.Error(), Cause: err}
	}
	c.setHeaders(req, false)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &LMUnreachableError{URL: c.BaseURL, Detail: "request timed out", Transient: true, Cause: err}
			}
			return nil, ctx.Err()
		}
		return nil, &LMUnreachableError{URL: c.BaseURL, Detail: safeNetDetail(err), Transient: true, Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &LMUnreachableError{URL: c.BaseURL, Detail: "request timed out", Transient: true, Cause: err}
			}
			return nil, ctx.Err()
		}
		return nil, &LMUnreachableError{URL: c.BaseURL, Detail: safeNetDetail(err), Transient: true, Cause: err}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &LMUnreachableError{URL: c.BaseURL, Detail: fmt.Sprintf("HTTP %d authentication rejected", resp.StatusCode), Transient: false}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &LMUnreachableError{URL: c.BaseURL, Detail: extractLMError(resp.StatusCode, raw), Transient: isTransientStatus(resp.StatusCode)}
	}
	var payload struct {
		Models []LMModel `json:"models"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, &LMUnreachableError{URL: c.BaseURL, Detail: "invalid /api/v1/models JSON"}
	}
	return payload.Models, nil
}

// ValidateModel verifies model presence, vision capability, and effective reasoning.
func (c *LMClient) ValidateModel(ctx context.Context, modelKey, reasoning string, reasoningExplicit bool) (LMModel, string, error) {
	models, err := c.ListModels(ctx)
	if err != nil {
		return LMModel{}, "", err
	}
	var matched *LMModel
	for i := range models {
		m := &models[i]
		if m.Key == modelKey {
			matched = m
			break
		}
		for _, inst := range m.LoadedInstances {
			if inst.ID == modelKey {
				matched = m
				break
			}
		}
		if matched != nil {
			break
		}
	}
	if matched == nil {
		return LMModel{}, "", &ModelNotFoundError{Model: modelKey, URL: c.BaseURL}
	}
	if matched.Capabilities != nil {
		if !matched.Capabilities.Vision {
			return LMModel{}, "", &ModelNoVisionError{Model: modelKey}
		}
	} else if matched.HasVisionAdapter != nil && !*matched.HasVisionAdapter {
		return LMModel{}, "", &ModelNoVisionError{Model: modelKey}
	}

	var allowed []string
	if matched.Capabilities != nil && matched.Capabilities.Reasoning != nil {
		allowed = matched.Capabilities.Reasoning.AllowedOptions
	}
	if len(allowed) == 0 {
		if reasoningExplicit && reasoning != "" {
			return LMModel{}, "", &ReasoningUnsupportedError{
				Model:     modelKey,
				Reasoning: reasoning,
				Allowed:   []string{"none"},
			}
		}
		return *matched, "", nil
	}
	if reasoning != "" && !slices.Contains(allowed, reasoning) {
		return LMModel{}, "", &ReasoningUnsupportedError{
			Model:     modelKey,
			Reasoning: reasoning,
			Allowed:   slices.Clone(allowed),
		}
	}
	return *matched, reasoning, nil
}

// DescribeImage sends one stateless vision prompt to POST /api/v1/chat.
func (c *LMClient) DescribeImage(ctx context.Context, req ChatRequest) (ChatResult, error) {
	bodyMap := map[string]any{
		"model": req.Model,
		"input": []map[string]string{
			{"type": "text", "content": req.UserPrompt},
			{"type": "image", "data_url": req.DataURL},
		},
		"temperature":       req.Temperature,
		"max_output_tokens": req.MaxOutputTokens,
		"store":             false,
	}
	if strings.TrimSpace(req.SystemPrompt) != "" {
		bodyMap["system_prompt"] = req.SystemPrompt
	}
	if req.Reasoning != "" {
		bodyMap["reasoning"] = req.Reasoning
	}
	encoded, err := json.Marshal(bodyMap)
	if err != nil {
		return ChatResult{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/api/v1/chat", bytes.NewReader(encoded))
	if err != nil {
		return ChatResult{}, &InferenceError{Message: err.Error(), Transient: false}
	}
	c.setHeaders(httpReq, true)
	resp, err := c.httpClient().Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ChatResult{}, &InferenceError{Message: "LM Studio request timed out", Transient: true}
		}
		if ctx.Err() != nil {
			return ChatResult{}, ctx.Err()
		}
		return ChatResult{}, &InferenceError{Message: safeNetDetail(err), Transient: true}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ChatResult{}, &InferenceError{Message: "LM Studio response timed out", Transient: true}
		}
		if ctx.Err() != nil {
			return ChatResult{}, ctx.Err()
		}
		return ChatResult{}, &InferenceError{Message: safeNetDetail(err), Transient: true}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ChatResult{}, &LMUnreachableError{URL: c.BaseURL, Detail: fmt.Sprintf("HTTP %d authentication rejected", resp.StatusCode)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResult{}, &InferenceError{
			StatusCode: resp.StatusCode,
			Message:    extractLMError(resp.StatusCode, raw),
			Transient:  isTransientStatus(resp.StatusCode),
		}
	}
	var payload struct {
		Output []struct {
			Type    string `json:"type"`
			Content string `json:"content"`
		} `json:"output"`
		Stats struct {
			InputTokens           int `json:"input_tokens"`
			TotalOutputTokens     int `json:"total_output_tokens"`
			ReasoningOutputTokens int `json:"reasoning_output_tokens"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ChatResult{}, &InferenceError{StatusCode: resp.StatusCode, Message: "invalid /api/v1/chat JSON response", Transient: false}
	}
	if req.MaxOutputTokens > 0 && payload.Stats.TotalOutputTokens >= req.MaxOutputTokens {
		return ChatResult{}, &InferenceError{
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("model output reached max_output_tokens (%d) and may be truncated; raise --max-tokens", req.MaxOutputTokens),
			Transient:  false,
		}
	}
	var parts []string
	for _, out := range payload.Output {
		if out.Type == "message" && strings.TrimSpace(out.Content) != "" {
			parts = append(parts, out.Content)
		}
	}
	cleaned, err := CleanDescription(strings.Join(parts, "\n"))
	if err != nil {
		return ChatResult{}, &InferenceError{StatusCode: resp.StatusCode, Message: err.Error(), Transient: false}
	}
	return ChatResult{
		Description:           cleaned,
		InputTokens:           payload.Stats.InputTokens,
		TotalOutputTokens:     payload.Stats.TotalOutputTokens,
		ReasoningOutputTokens: payload.Stats.ReasoningOutputTokens,
	}, nil
}
