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
	"slices"
	"strings"
)

// URL validation sentinel errors keep credentials out of error strings.
var (
	ErrURLEmpty       = errors.New("URL is empty")
	ErrURLSyntax      = errors.New("invalid URL syntax")
	ErrURLScheme      = errors.New("unsupported URL scheme")
	ErrURLHostEmpty   = errors.New("URL host is empty")
	ErrURLCredentials = errors.New("URL must not include user credentials")
)

// UnreachableError reports a transport or authentication failure reaching Eagle.
type UnreachableError struct {
	URL       string
	Detail    string
	Transient bool
	Cause     error
}

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("eagle unreachable at %s: %s", e.URL, e.Detail)
}
func (e *UnreachableError) Unwrap() error { return e.Cause }

// APIError reports an application-level HTTP or JSend error from Eagle.
type APIError struct {
	URL        string
	Endpoint   string
	StatusCode int
	Message    string
	Transient  bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("eagle %s failed (status %d): %s", e.Endpoint, e.StatusCode, e.Message)
}

// ValidateHTTPURL checks that raw uses http or https, has a host, and carries no userinfo.
func ValidateHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrURLEmpty
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", ErrURLSyntax
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", ErrURLScheme
	}
	if parsed.Host == "" {
		return "", ErrURLHostEmpty
	}
	if parsed.User != nil {
		return "", ErrURLCredentials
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
	reqCtx := ctx
	cancel := func() {}
	if c.RequestTimeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, c.RequestTimeout)
	}
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, target, body)
	if err != nil {
		return nil, &UnreachableError{URL: c.BaseURL, Detail: err.Error(), Cause: err}
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &UnreachableError{URL: c.BaseURL, Detail: "request timed out", Transient: true, Cause: err}
			}
			return nil, ctx.Err()
		}
		return nil, &UnreachableError{URL: c.BaseURL, Detail: safeNetDetail(err), Transient: true, Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, &UnreachableError{URL: c.BaseURL, Detail: "request timed out", Transient: true, Cause: err}
			}
			return nil, ctx.Err()
		}
		return nil, &UnreachableError{URL: c.BaseURL, Detail: safeNetDetail(err), Transient: true, Cause: err}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, &UnreachableError{URL: c.BaseURL, Detail: fmt.Sprintf("HTTP %d authentication rejected", resp.StatusCode), Transient: false}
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
			URL:        c.BaseURL,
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
		return nil, &APIError{URL: c.BaseURL, Endpoint: path, StatusCode: resp.StatusCode, Message: msg}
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
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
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

// anyNew records the IDs of one page and reports whether it held a new one.
// A server that ignores the offset would otherwise be read forever.
func anyNew[T any](seen map[string]bool, page []T, id func(T) string) bool {
	before := len(seen)
	for _, v := range page {
		seen[id(v)] = true
	}
	return len(seen) > before
}

func tagsMatch(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			return false
		}
	}
	return true
}

func decodeVerifiedItem(baseURL, endpoint, wantID string, raw json.RawMessage) (*EagleItem, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, &APIError{URL: baseURL, Endpoint: endpoint, StatusCode: http.StatusOK, Message: "invalid item JSON object"}
	}
	rawTags, hasTags := rawMap["tags"]
	if !hasTags || bytes.Equal(bytes.TrimSpace(rawTags), []byte("null")) {
		return nil, &APIError{URL: baseURL, Endpoint: endpoint, StatusCode: http.StatusOK, Message: "item response omitted tags array"}
	}
	var item EagleItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, &APIError{URL: baseURL, Endpoint: endpoint, StatusCode: http.StatusOK, Message: "invalid item payload"}
	}
	if item.ID != wantID {
		return nil, &APIError{URL: baseURL, Endpoint: endpoint, StatusCode: http.StatusOK, Message: fmt.Sprintf("item response ID %q did not match %q", item.ID, wantID)}
	}
	if item.Tags == nil {
		item.Tags = []string{}
	}
	return &item, nil
}

// ThumbnailPath queries legacy V1 GET /api/item/thumbnail as a read-only fallback.
func (c *EagleClient) ThumbnailPath(ctx context.Context, id string) (string, error) {
	q := url.Values{}
	q.Set("id", id)
	data, err := c.doJSON(ctx, http.MethodGet, "/api/item/thumbnail", q, nil)
	if err != nil {
		return "", err
	}
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil || strings.TrimSpace(raw) == "" {
		return "", &APIError{URL: c.BaseURL, Endpoint: "/api/item/thumbnail", StatusCode: http.StatusOK, Message: "missing thumbnail path"}
	}
	return decodeEaglePath(raw), nil
}
