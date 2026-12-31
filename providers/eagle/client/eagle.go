// Package client implements typed HTTP clients for Eagle 4 Web API v2
// and LM Studio REST API v1, plus bounded local image loading.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	// DefaultEagleURL is the documented localhost Eagle 4 API origin.
	DefaultEagleURL = "http://127.0.0.1:41595"
	// DefaultLMURL is the documented localhost LM Studio API origin.
	DefaultLMURL = "http://127.0.0.1:1234"
	// MaxAnnotationRunes matches Eagle 4's documented 10,000-character limit.
	MaxAnnotationRunes = 10000

	maxAPIResponseBytes = 32 << 20
	folderPageSize      = 200
	itemPageSize        = 1000
)

var itemFields = []string{
	"id", "name", "ext", "annotation", "tags", "folders",
	"isDeleted", "noThumbnail", "width", "height", "size", "modificationTime",
}

// EagleClient talks to one Eagle 4 Local Web API v2 server.
type EagleClient struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

// AppInfo describes the running Eagle application.
type AppInfo struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
}

// LibraryInfo describes the active Eagle library.
type LibraryInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// EagleFolder mirrors one node in Eagle's folder tree.
type EagleFolder struct {
	ID                   string        `json:"id"`
	Name                 string        `json:"name"`
	Description          string        `json:"description"`
	Children             []EagleFolder `json:"children"`
	ImageCount           int           `json:"imageCount"`
	DescendantImageCount int           `json:"descendantImageCount"`
}

// EagleItem mirrors one item returned by Eagle V2 item/get.
type EagleItem struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Ext              string   `json:"ext"`
	Annotation       string   `json:"annotation"`
	Tags             []string `json:"tags"`
	Folders          []string `json:"folders"`
	IsDeleted        bool     `json:"isDeleted"`
	NoThumbnail      bool     `json:"noThumbnail"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	Size             int64    `json:"size"`
	ModificationTime int64    `json:"modificationTime"`
}

// UnreachableError reports a transport or authentication failure reaching Eagle.
type UnreachableError struct {
	URL    string
	Detail string
	Cause  error
}

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("eagle unreachable at %s: %s", e.URL, e.Detail)
}
func (e *UnreachableError) Unwrap() error { return e.Cause }

// APIError reports an application-level HTTP or JSend error from Eagle.
type APIError struct {
	Endpoint   string
	StatusCode int
	Message    string
	Transient  bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("eagle %s failed (status %d): %s", e.Endpoint, e.StatusCode, e.Message)
}

// AppInfo queries GET /api/v2/app/info.
func (c *EagleClient) AppInfo(ctx context.Context) (AppInfo, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/api/v2/app/info", nil, nil)
	if err != nil {
		return AppInfo{}, err
	}
	var info AppInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return AppInfo{}, &APIError{Endpoint: "/api/v2/app/info", StatusCode: http.StatusOK, Message: "invalid app info JSON"}
	}
	return info, nil
}

// LibraryInfo queries GET /api/v2/library/info and extracts the library path.
func (c *EagleClient) LibraryInfo(ctx context.Context) (LibraryInfo, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/api/v2/library/info", nil, nil)
	if err != nil {
		return LibraryInfo{}, err
	}
	var raw struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Library struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"library"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return LibraryInfo{}, &APIError{Endpoint: "/api/v2/library/info", StatusCode: http.StatusOK, Message: "invalid library info JSON"}
	}
	info := LibraryInfo{Name: raw.Name, Path: raw.Path}
	if info.Path == "" {
		info.Path = raw.Library.Path
	}
	if info.Name == "" {
		info.Name = raw.Library.Name
	}
	return info, nil
}

// ListFolders paginates POST /api/v2/folder/get to fetch the full root folder tree.
func (c *EagleClient) ListFolders(ctx context.Context) ([]EagleFolder, error) {
	var all []EagleFolder
	offset := 0
	for {
		req := map[string]any{"offset": offset, "limit": folderPageSize}
		data, err := c.doJSON(ctx, http.MethodPost, "/api/v2/folder/get", nil, req)
		if err != nil {
			return nil, err
		}
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) > 0 && trimmed[0] == '[' {
			var direct []EagleFolder
			if err := json.Unmarshal(trimmed, &direct); err != nil {
				return nil, &APIError{Endpoint: "/api/v2/folder/get", StatusCode: http.StatusOK, Message: "invalid folder array JSON"}
			}
			return direct, nil
		}
		var page struct {
			Data   []EagleFolder `json:"data"`
			Total  int           `json:"total"`
			Offset int           `json:"offset"`
			Limit  int           `json:"limit"`
		}
		if err := json.Unmarshal(trimmed, &page); err != nil {
			return nil, &APIError{Endpoint: "/api/v2/folder/get", StatusCode: http.StatusOK, Message: "invalid folder page JSON"}
		}
		all = append(all, page.Data...)
		if len(page.Data) == 0 {
			break
		}
		offset += len(page.Data)
		if page.Total > 0 && offset >= page.Total {
			break
		}
		if page.Total == 0 && len(page.Data) < folderPageSize {
			break
		}
	}
	return all, nil
}

// ListFolderItems paginates POST /api/v2/item/get for one folder ID.
// Eagle 4 treats multiple folder IDs as an intersection, so callers query one ID at a time.
func (c *EagleClient) ListFolderItems(ctx context.Context, folderID string) ([]EagleItem, error) {
	var all []EagleItem
	offset := 0
	for {
		req := map[string]any{
			"folders": []string{folderID},
			"fields":  itemFields,
			"offset":  offset,
			"limit":   itemPageSize,
		}
		data, err := c.doJSON(ctx, http.MethodPost, "/api/v2/item/get", nil, req)
		if err != nil {
			return nil, err
		}
		var page struct {
			Data   []EagleItem `json:"data"`
			Total  int         `json:"total"`
			Offset int         `json:"offset"`
			Limit  int         `json:"limit"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, &APIError{Endpoint: "/api/v2/item/get", StatusCode: http.StatusOK, Message: "invalid item page JSON"}
		}
		all = append(all, page.Data...)
		if len(page.Data) == 0 {
			break
		}
		offset += len(page.Data)
		if page.Total > 0 && offset >= page.Total {
			break
		}
		if page.Total == 0 && len(page.Data) < itemPageSize {
			break
		}
	}
	return all, nil
}

// GetItem fetches the latest item metadata by ID via POST /api/v2/item/get.
func (c *EagleClient) GetItem(ctx context.Context, id string) (*EagleItem, error) {
	req := map[string]any{
		"id":     id,
		"fields": itemFields,
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/api/v2/item/get", nil, req)
	if err != nil {
		return nil, err
	}
	var page struct {
		Data []EagleItem `json:"data"`
	}
	if err := json.Unmarshal(data, &page); err == nil && page.Data != nil {
		if len(page.Data) == 0 {
			return nil, nil
		}
		item := page.Data[0]
		return &item, nil
	}
	var single EagleItem
	if err := json.Unmarshal(data, &single); err == nil && single.ID != "" {
		return &single, nil
	}
	return nil, nil
}

// UpdateItem writes annotation and tags in one POST /api/v2/item/update request.
func (c *EagleClient) UpdateItem(ctx context.Context, id, annotation string, tags []string) (EagleItem, error) {
	if tags == nil {
		tags = []string{}
	}
	req := map[string]any{
		"id":         id,
		"annotation": annotation,
		"tags":       tags,
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/api/v2/item/update", nil, req)
	if err != nil {
		return EagleItem{}, err
	}
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("false")) || bytes.Equal(trimmed, []byte("null")) {
		return EagleItem{}, &APIError{Endpoint: "/api/v2/item/update", StatusCode: http.StatusOK, Message: "item not found during update"}
	}
	var updated EagleItem
	if err := json.Unmarshal(trimmed, &updated); err != nil {
		return EagleItem{}, &APIError{Endpoint: "/api/v2/item/update", StatusCode: http.StatusOK, Message: "invalid update response JSON"}
	}
	return updated, nil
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
		return "", &APIError{Endpoint: "/api/item/thumbnail", StatusCode: http.StatusOK, Message: "missing thumbnail path"}
	}
	return decodeEaglePath(raw), nil
}
