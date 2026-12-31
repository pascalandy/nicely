package eaglefake

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"time"
)

func (s *Server) handleLM(w http.ResponseWriter, r *http.Request) {
	if s.rejected(&s.RejectLM, w) {
		return
	}
	s.mu.Lock()
	wantToken := s.LMToken
	s.mu.Unlock()
	if wantToken != "" && r.Header.Get("Authorization") != "Bearer "+wantToken {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"message": "Unauthorized"}})
		return
	}
	switch r.URL.Path {
	case "/api/v1/models":
		s.mu.Lock()
		hangModels := s.HangLMModels
		models := slices.Clone(s.Models)
		s.mu.Unlock()
		if hangModels > 0 {
			select {
			case <-time.After(hangModels):
			case <-r.Context().Done():
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": models})
	case "/api/v1/chat":
		s.handleLMChat(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]any{"message": "not found"}})
	}
}

func (s *Server) handleLMChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model           string `json:"model"`
		SystemPrompt    string `json:"system_prompt"`
		Reasoning       string `json:"reasoning"`
		Store           *bool  `json:"store"`
		MaxOutputTokens int    `json:"max_output_tokens"`
		Input           []struct {
			Type    string `json:"type"`
			Content string `json:"content"`
			DataURL string `json:"data_url"`
		} `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"message": "invalid JSON"}})
		return
	}
	var dataURL string
	for _, in := range req.Input {
		if in.Type == "image" {
			dataURL = in.DataURL
		}
	}
	wPx, hPx := decodeDataURLDims(dataURL)
	recCall := ChatCall{
		Model:           req.Model,
		SystemPrompt:    req.SystemPrompt,
		Reasoning:       req.Reasoning,
		Store:           req.Store,
		MaxOutputTokens: req.MaxOutputTokens,
		DataURL:         dataURL,
		DecodedWidth:    wPx,
		DecodedHeight:   hPx,
	}

	s.mu.Lock()
	callIndex := len(s.ChatCalls)
	s.ChatCalls = append(s.ChatCalls, recCall)
	onStart := s.OnChatStart
	key := fmt.Sprintf("call:%d", callIndex)
	hang := s.HangItem[key]
	if hang == 0 {
		hang = s.HangItem["any"]
	}
	permErr := s.FailItemPermanent[key]
	onceLeft := s.FailItemOnce[key]
	if onceLeft > 0 {
		s.FailItemOnce[key] = onceLeft - 1
	}
	leakThink := s.LeakThinkItem[key] || s.LeakThinkItem["any"]
	unclosedThink := s.UnclosedThinkItem[key]
	truncateOut := s.TruncateItem[key] || s.TruncateItem["any"]
	reasoningRejected := false
	if req.Reasoning != "" {
		for _, m := range s.Models {
			if m.Key != req.Model {
				continue
			}
			if m.Capabilities == nil || m.Capabilities.Reasoning == nil || !slices.Contains(m.Capabilities.Reasoning.AllowedOptions, req.Reasoning) {
				reasoningRejected = true
			}
			break
		}
	}
	s.mu.Unlock()

	if onStart != nil {
		onStart(callIndex, recCall)
	}
	if reasoningRejected {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"message": "reasoning setting not supported by this model"},
		})
		return
	}
	if hang > 0 {
		select {
		case <-time.After(hang):
		case <-r.Context().Done():
			return
		}
	}
	if onceLeft > 0 {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": map[string]any{"message": "temporary model overload"},
		})
		return
	}
	if permErr != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"message": permErr},
		})
		return
	}

	content := fmt.Sprintf("Une photographie montrant un sujet net (appel %d, %dx%d). Texte visible : \"DEMO\".", callIndex+1, wPx, hPx)
	totalOut := 32
	if truncateOut {
		content = "A dog runs across the"
		totalOut = max(req.MaxOutputTokens, 512)
	}
	if leakThink {
		content = "<think>internal reasoning leak</think>\n" + content
	}
	if unclosedThink {
		content = "<think>never finished thinking..."
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"model_instance_id": req.Model,
		"output": []map[string]string{
			{"type": "message", "content": content},
		},
		"stats": map[string]any{
			"input_tokens":            256,
			"total_output_tokens":     totalOut,
			"reasoning_output_tokens": 0,
		},
	})
}

func containsAll(have, want []string) bool {
	for _, w := range want {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func makeSamplePNG(w, h int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8((x * 255) / max(w, 1)), G: uint8((y * 255) / max(h, 1)), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeDataURLDims(dataURL string) (int, int) {
	idx := strings.Index(dataURL, ",")
	if idx < 0 {
		return 0, 0
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[idx+1:])
	if err != nil {
		return 0, 0
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
