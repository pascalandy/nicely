package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// ValidateHTTPURL checks that raw uses http or https with a non-empty host.
func ValidateHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("URL is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", errors.New("URL host is empty")
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func (c *EagleClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

func (c *EagleClient) endpointURL(path string, extraQuery url.Values) (string, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	parsed, err := url.Parse(base + path)
	if err != nil {
		return "", err
	}
	q := parsed.Query()
	for k, vals := range extraQuery {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	if c.Token != "" {
		q.Set("token", c.Token)
	}
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

type jsendEnvelope struct {
	Status  string          `json:"status"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}

func (c *EagleClient) doJSON(ctx context.Context, method, path string, query url.Values, payload any) (json.RawMessage, error) {
	target, err := c.endpointURL(path, query)
	if err != nil {
		return nil, &UnreachableError{URL: c.BaseURL, Detail: err.Error(), Cause: err}
	}
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, &UnreachableError{URL: c.BaseURL, Detail: err.Error(), Cause: err}
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &UnreachableError{URL: c.BaseURL, Detail: safeNetDetail(err), Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &UnreachableError{URL: c.BaseURL, Detail: safeNetDetail(err), Cause: err}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &UnreachableError{URL: c.BaseURL, Detail: fmt.Sprintf("HTTP %d authentication rejected", resp.StatusCode)}
	}
	var env jsendEnvelope
	_ = json.Unmarshal(raw, &env)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(env.Message)
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, &APIError{
			Endpoint:   path,
			StatusCode: resp.StatusCode,
			Message:    msg,
			Transient:  isTransientStatus(resp.StatusCode),
		}
	}
	if env.Status != "success" {
		msg := strings.TrimSpace(env.Message)
		if msg == "" {
			msg = "Eagle API returned non-success status"
		}
		return nil, &APIError{Endpoint: path, StatusCode: resp.StatusCode, Message: msg}
	}
	return env.Data, nil
}

func decodeEaglePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "file://") {
		if parsed, err := url.Parse(trimmed); err == nil && parsed.Path != "" {
			return parsed.Path
		}
		trimmed = strings.TrimPrefix(trimmed, "file://")
	}
	if decoded, err := url.PathUnescape(trimmed); err == nil && decoded != "" {
		return decoded
	}
	return trimmed
}

func isTransientStatus(code int) bool {
	return code == http.StatusRequestTimeout ||
		code == http.StatusTooManyRequests ||
		code == http.StatusInternalServerError ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func safeNetDetail(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		err = urlErr.Err
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "request timed out"
	}
	return err.Error()
}
