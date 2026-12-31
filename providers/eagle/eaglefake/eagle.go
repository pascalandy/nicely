package eaglefake

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

func (s *Server) handleEagle(w http.ResponseWriter, r *http.Request) {
	if s.rejected(&s.RejectEagle, w) {
		return
	}
	s.mu.Lock()
	wantToken := s.EagleToken
	hang := s.HangEagle[r.URL.Path]
	if hang == 0 {
		hang = s.HangEagle["any"]
	}
	s.mu.Unlock()
	if hang > 0 {
		select {
		case <-time.After(hang):
		case <-r.Context().Done():
			return
		}
	}
	if wantToken != "" && r.URL.Query().Get("token") != wantToken {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"status": "error", "message": "Unauthorized"})
		return
	}
	switch r.URL.Path {
	case "/api/v2/app/info":
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"data":   map[string]any{"version": "4.0.0", "buildVersion": "20260401", "platform": "darwin"},
		})
	case "/api/v2/library/info":
		s.mu.Lock()
		path := s.LibraryPath
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"data":   map[string]any{"name": "demo.library", "path": path},
		})
	case "/api/v2/folder/get":
		s.handleFolderGet(w, r)
	case "/api/v2/item/get":
		s.handleItemGet(w, r)
	case "/api/v2/item/update":
		s.handleItemUpdate(w, r)
	case "/api/item/thumbnail":
		s.handleV1Thumbnail(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"status": "error", "message": "not found"})
	}
}

func (s *Server) handleFolderGet(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	failOnce := s.FailFolderOnce > 0
	if failOnce {
		s.FailFolderOnce--
	}
	folderErr := s.FolderError
	roots := slices.Clone(s.Folders)
	s.mu.Unlock()
	if failOnce {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "message": "temporary folder scan error"})
		return
	}
	if folderErr != "" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "message": folderErr})
		return
	}
	var req struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Limit <= 0 {
		req.Limit = 50
	}
	start := min(req.Offset, len(roots))
	end := min(start+req.Limit, len(roots))
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"data": map[string]any{
			"data":   roots[start:end],
			"total":  len(roots),
			"offset": req.Offset,
			"limit":  req.Limit,
		},
	})
}

func (s *Server) handleItemGet(w http.ResponseWriter, r *http.Request) {
	// Faithfully reproduce Eagle 4.0.0 build 20260401 GET fields bug.
	if r.Method == http.MethodGet && r.URL.Query().Get("fields") != "" {
		s.mu.Lock()
		s.LastGetFieldsBugHit = true
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"status":  "error",
			"message": "fields.forEach is not a function",
		})
		return
	}
	var req struct {
		ID      string   `json:"id"`
		Folders []string `json:"folders"`
		Fields  []string `json:"fields"`
		Offset  int      `json:"offset"`
		Limit   int      `json:"limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": "error", "message": "invalid JSON"})
		return
	}
	if req.Limit <= 0 {
		req.Limit = 50
	}
	if req.Limit > 1000 {
		req.Limit = 1000
	}

	s.mu.Lock()
	malformedMode := ""
	if req.ID != "" {
		malformedMode = s.MalformedItemGet[req.ID]
	}
	var matched []client.EagleItem
	for _, id := range s.ItemOrder {
		rec := s.Items[id]
		if req.ID != "" && rec.Item.ID != req.ID {
			continue
		}
		// Faithfully enforce Eagle 4 intersection semantics on multiple folder IDs.
		if len(req.Folders) > 0 && !containsAll(rec.Item.Folders, req.Folders) {
			continue
		}
		cp := rec.Item
		cp.Tags = slices.Clone(rec.Item.Tags)
		cp.Folders = slices.Clone(rec.Item.Folders)
		matched = append(matched, cp)
	}
	s.mu.Unlock()

	if malformedMode == "omit-tags" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"data": map[string]any{
				"data": []map[string]any{{"id": req.ID, "name": "broken", "ext": "png"}},
			},
		})
		return
	}
	if malformedMode == "wrong-id" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"data": map[string]any{
				"data": []map[string]any{{"id": "DIFFERENT_ID", "name": "wrong", "ext": "png", "tags": []string{}}},
			},
		})
		return
	}

	start := min(req.Offset, len(matched))
	end := min(start+req.Limit, len(matched))
	page := matched[start:end]
	if page == nil {
		page = []client.EagleItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"data": map[string]any{
			"data":   page,
			"total":  len(matched),
			"offset": req.Offset,
			"limit":  req.Limit,
		},
	})
}

func (s *Server) handleItemUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID         string    `json:"id"`
		Annotation *string   `json:"annotation"`
		Tags       *[]string `json:"tags"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": "error", "message": "invalid JSON"})
		return
	}
	s.mu.Lock()
	if status := s.UpdateStatus; status != 0 {
		s.UpdateCalls++
		s.mu.Unlock()
		writeJSON(w, status, map[string]any{"status": "error", "message": "update refused"})
		return
	}
	rec, ok := s.Items[req.ID]
	if !ok {
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"status": "success", "data": false})
		return
	}
	if left := s.FailUpdateOnce[req.ID]; left > 0 {
		s.FailUpdateOnce[req.ID] = left - 1
		if s.OnBeforeUpdate != nil {
			s.OnBeforeUpdate(req.ID, rec)
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "message": "temporary eagle update failure"})
		return
	}
	if s.OnBeforeUpdate != nil {
		s.OnBeforeUpdate(req.ID, rec)
	}
	if req.Annotation != nil {
		if len([]rune(*req.Annotation)) > client.MaxAnnotationRunes {
			s.mu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "message": "annotation too long"})
			return
		}
		rec.Item.Annotation = *req.Annotation
	}
	// Faithfully replace the complete tags slice when provided.
	if req.Tags != nil {
		rec.Item.Tags = slices.Clone(*req.Tags)
	}
	rec.UpdateCount++
	s.UpdateCalls++
	dropResp := s.DropUpdateResponseOnce[req.ID]
	if dropResp {
		delete(s.DropUpdateResponseOnce, req.ID)
	}
	updated := rec.Item
	updated.Tags = slices.Clone(rec.Item.Tags)
	if s.LoseTagOnce[req.ID] && len(rec.Item.Tags) > 0 {
		delete(s.LoseTagOnce, req.ID)
		rec.Item.Tags = rec.Item.Tags[:len(rec.Item.Tags)-1]
	}
	if damage := s.DamageOnce[req.ID]; damage != nil {
		delete(s.DamageOnce, req.ID)
		damage(&rec.Item)
	}
	s.mu.Unlock()
	if dropResp {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "message": "response lost after commit"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success", "data": updated})
}

func (s *Server) handleV1Thumbnail(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.mu.Lock()
	failStatus := s.FailThumbStatus
	rec, ok := s.Items[id]
	lib := s.LibraryPath
	s.mu.Unlock()
	if failStatus != 0 {
		writeJSON(w, failStatus, map[string]any{"status": "error", "message": "thumbnail service error"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"status": "error", "message": "not found"})
		return
	}
	thumb := filepath.Join(lib, "images", id+".info", rec.Item.Name+"_thumbnail.png")
	if _, err := os.Stat(thumb); err != nil {
		thumb = filepath.Join(lib, "images", id+".info", rec.Item.Name+"."+rec.Item.Ext)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"data":   url.PathEscape(thumb),
	})
}
