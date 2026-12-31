package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

// LMUnreachableError reports a transport or auth failure reaching LM Studio.
type LMUnreachableError struct {
	URL       string
	Detail    string
	Transient bool
	Cause     error
}

func (e *LMUnreachableError) Error() string {
	return fmt.Sprintf("lm studio unreachable at %s: %s", e.URL, e.Detail)
}
func (e *LMUnreachableError) Unwrap() error { return e.Cause }

// ModelNotFoundError reports that the requested model is absent from /api/v1/models.
type ModelNotFoundError struct {
	Model string
	URL   string
}

func (e *ModelNotFoundError) Error() string {
	return fmt.Sprintf("model %q not found at %s", e.Model, e.URL)
}

// ModelNoVisionError reports that the selected model lacks vision capability.
type ModelNoVisionError struct{ Model string }

func (e *ModelNoVisionError) Error() string {
	return fmt.Sprintf("model %q does not support vision", e.Model)
}

// ReasoningUnsupportedError reports an invalid reasoning level for the model.
type ReasoningUnsupportedError struct {
	Model     string
	Reasoning string
	Allowed   []string
}

func (e *ReasoningUnsupportedError) Error() string {
	return fmt.Sprintf("model %q rejects reasoning %q", e.Model, e.Reasoning)
}

// InferenceError reports a per-image inference failure.
type InferenceError struct {
	StatusCode int
	Message    string
	Transient  bool
}

func (e *InferenceError) Error() string { return e.Message }

// CleanDescription removes leaked think tags and validates Eagle's length limit.
func CleanDescription(raw string) (string, error) {
	text := raw
	for {
		lower := strings.ToLower(text)
		start := strings.Index(lower, "<think>")
		if start < 0 {
			break
		}
		endRel := strings.Index(lower[start+len("<think>"):], "</think>")
		if endRel < 0 {
			return "", errors.New("model output ended inside an unclosed <think> block")
		}
		end := start + len("<think>") + endRel + len("</think>")
		text = text[:start] + text[end:]
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("model returned an empty description")
	}
	if utf8.RuneCountInString(text) > MaxAnnotationRunes {
		return "", fmt.Errorf("description exceeds Eagle's %d-character limit", MaxAnnotationRunes)
	}
	return text, nil
}

func extractLMError(status int, raw []byte) string {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil {
		if msg := strings.TrimSpace(envelope.Error.Message); msg != "" {
			return fmt.Sprintf("HTTP %d: %s", status, msg)
		}
		if msg := strings.TrimSpace(envelope.Message); msg != "" {
			return fmt.Sprintf("HTTP %d: %s", status, msg)
		}
	}
	if body := strings.TrimSpace(string(raw)); body != "" {
		if len(body) > 200 {
			body = body[:200]
		}
		return fmt.Sprintf("HTTP %d: %s", status, body)
	}
	return fmt.Sprintf("HTTP %d %s", status, http.StatusText(status))
}
