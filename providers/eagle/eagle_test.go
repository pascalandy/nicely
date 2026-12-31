package eagle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientPaginationAndTagPreservation(t *testing.T) {
	var updates []map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/folder/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"data": []folder{{ID: "root", Name: "Photos"}, {ID: "child", Name: "Trips", ParentID: "root"}}, "total": 2}})
		case "/item/get":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if ids, ok := req["ids"].([]any); ok && len(ids) == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"data": []item{{ID: "one", Tags: []string{"keep"}}}, "total": 1}})
				return
			}
			offset := int(req["offset"].(float64))
			items := []item{{ID: "one", Tags: []string{"keep"}}}
			if offset == pageSize {
				items = []item{{ID: "two"}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"data": items, "total": pageSize + 1}})
		case "/item/update":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			updates = append(updates, req)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	c := client{http: s.Client(), eagle: s.URL, lm: s.URL}
	folders, p := c.folders(context.Background())
	if p != nil || len(folders) != 2 {
		t.Fatalf("folders: %#v %v", folders, p)
	}
	items, p := c.items(context.Background(), map[string]bool{"root": true})
	if p != nil || len(items) != 2 {
		t.Fatalf("items: %d %v", len(items), p)
	}
	if err := c.update(context.Background(), "one", "a description", []string{"keep", "described"}); err != nil {
		t.Fatal(err)
	}
	if got := updates[0]["tags"].([]any); strings.Join([]string{got[0].(string), got[1].(string)}, ",") != "keep,described" {
		t.Fatalf("tags were not preserved: %#v", got)
	}
}

func TestFlattenFoldersUsesDocumentedChildren(t *testing.T) {
	got := flattenFolders([]folder{{ID: "root", Name: "Root", Children: []folder{{ID: "child", Name: "Child", Children: []folder{{ID: "leaf", Name: "Leaf"}}}}}})
	if len(got) != 3 || got[1].ParentID != "root" || got[2].ParentID != "child" {
		t.Fatalf("flattened folders = %#v", got)
	}
}
