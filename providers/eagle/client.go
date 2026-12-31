package eagle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
)

type client struct {
	http      *http.Client
	eagle, lm string
}

func (c client) request(ctx context.Context, method, endpoint string, body any) (json.RawMessage, *contract.Problem) {
	requestCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(requestCtx, method, endpoint, reader)
	if err != nil {
		return nil, httpProblem(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, httpProblem(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, httpProblem(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpProblem(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	var j jsend
	if json.Unmarshal(b, &j) != nil || j.Status != "success" || len(j.Data) == 0 {
		return nil, httpProblem(errors.New("invalid JSend success response"))
	}
	return j.Data, nil
}

func (c client) lmRequest(ctx context.Context, body any) (json.RawMessage, *contract.Problem) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, httpProblem(err)
	}
	requestCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, c.lm+"/chat/completions", strings.NewReader(string(data)))
	if err != nil {
		return nil, httpProblem(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, httpProblem(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpProblem(errors.New("LM Studio returned a non-success status"))
	}
	result, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, httpProblem(err)
	}
	return result, nil
}

func (c client) folders(ctx context.Context) ([]folder, *contract.Problem) {
	var all []folder
	for off := 0; ; off += pageSize {
		raw, p := c.request(ctx, http.MethodGet, c.eagle+"/folder/get?limit=1000&offset="+fmt.Sprint(off), nil)
		if p != nil {
			return nil, p
		}
		var pg page
		if json.Unmarshal(raw, &pg) != nil {
			return nil, httpProblem(errors.New("invalid folder page"))
		}
		var list []folder
		if json.Unmarshal(pg.Data, &list) != nil {
			return nil, httpProblem(errors.New("invalid folder data"))
		}
		all = append(all, flattenFolders(list)...)
		if off+pageSize >= pg.Total || len(list) == 0 {
			unique := make([]folder, 0, len(all))
			seen := map[string]bool{}
			for _, f := range all {
				if !seen[f.ID] {
					seen[f.ID] = true
					unique = append(unique, f)
				}
			}
			return unique, nil
		}
	}
}

func flattenFolders(input []folder) []folder {
	var out []folder
	var walk func(folder, string)
	walk = func(f folder, parent string) {
		if f.ParentID == "" {
			if f.Parent != "" {
				f.ParentID = f.Parent
			} else {
				f.ParentID = parent
			}
		}
		children := f.Children
		f.Children = nil
		out = append(out, f)
		for _, child := range children {
			walk(child, f.ID)
		}
	}
	for _, f := range input {
		walk(f, "")
	}
	return out
}

func (c client) items(ctx context.Context, folders map[string]bool) ([]item, *contract.Problem) {
	ids := []string{}
	for id := range folders {
		ids = append(ids, id)
	}
	var all []item
	for off := 0; ; off += pageSize {
		raw, p := c.request(ctx, http.MethodPost, c.eagle+"/item/get", map[string]any{"folders": ids, "fields": []string{"id", "name", "annotation", "tags", "filePath", "fileURL", "url", "thumbnailURL"}, "offset": off, "limit": pageSize})
		if p != nil {
			return nil, p
		}
		var pg page
		if json.Unmarshal(raw, &pg) != nil {
			return nil, httpProblem(errors.New("invalid item page"))
		}
		var list []item
		if json.Unmarshal(pg.Data, &list) != nil {
			return nil, httpProblem(errors.New("invalid item data"))
		}
		all = append(all, list...)
		if off+pageSize >= pg.Total || len(list) == 0 {
			return all, nil
		}
	}
}

func (c client) item(ctx context.Context, id string) (item, *contract.Problem) {
	raw, p := c.request(ctx, http.MethodPost, c.eagle+"/item/get", map[string]any{"ids": []string{id}, "fields": []string{"id", "name", "annotation", "tags", "filePath", "fileURL", "url", "thumbnailURL"}, "offset": 0, "limit": 1})
	if p != nil {
		return item{}, p
	}
	var pg page
	var list []item
	if json.Unmarshal(raw, &pg) != nil || json.Unmarshal(pg.Data, &list) != nil || len(list) != 1 {
		return item{}, httpProblem(errors.New("item read-back did not return one item"))
	}
	return list[0], nil
}

func (c client) update(ctx context.Context, id, text string, tags []string) error {
	_, p := c.request(ctx, http.MethodPost, c.eagle+"/item/update", map[string]any{"id": id, "annotation": text, "tags": tags})
	if p != nil {
		return errors.New(p.Message)
	}
	return nil
}

func (c client) infer(ctx context.Context, it item, model, prompt string) (string, *contract.Problem) {
	src := it.FilePath
	if src == "" {
		src = it.FileURL
	}
	if src == "" {
		src = it.ThumbnailURL
	}
	if src == "" && looksLikeImageURL(it.URL) {
		src = it.URL
	}
	if src == "" {
		return "", httpProblem(errors.New("item has no usable image source"))
	}
	imageURL := src
	if strings.HasPrefix(src, "file://") {
		parsed, err := url.Parse(src)
		if err != nil {
			return "", httpProblem(errors.New("invalid local image URL"))
		}
		src = parsed.Path
		imageURL = src
	}
	if !strings.HasPrefix(imageURL, "http://") && !strings.HasPrefix(imageURL, "https://") && !strings.HasPrefix(imageURL, "data:") {
		b, err := os.ReadFile(filepath.Clean(src))
		if err != nil {
			return "", httpProblem(err)
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(src)), ".")
		mime := "image/jpeg"
		switch ext {
		case "png":
			mime = "image/png"
		case "webp":
			mime = "image/webp"
		case "gif":
			mime = "image/gif"
		}
		imageURL = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
	}
	body := map[string]any{"model": model, "messages": []any{map[string]any{"role": "user", "content": []any{map[string]string{"type": "text", "text": prompt}, map[string]any{"type": "image_url", "image_url": map[string]string{"url": imageURL}}}}}}
	raw, p := c.lmRequest(ctx, body)
	if p != nil {
		return "", p
	}
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &r) != nil || len(r.Choices) == 0 || strings.TrimSpace(r.Choices[0].Message.Content) == "" {
		return "", httpProblem(errors.New("LM Studio returned no description"))
	}
	return strings.TrimSpace(r.Choices[0].Message.Content), nil
}

func looksLikeImageURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(filepath.Ext(parsed.Path)) {
	case ".avif", ".gif", ".jpeg", ".jpg", ".png", ".webp":
		return true
	default:
		return false
	}
}
