package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRepeatedPageEndsTheScan(t *testing.T) {
	requests := 0
	page := `{"status":"success","data":{"data":[` + strings.TrimSuffix(strings.Repeat(`{"id":"same","tags":[]},`, 1000), ",") + `]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		if requests > 5 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()
	c := &EagleClient{BaseURL: srv.URL}
	_, itemErr := c.ListFolderItems(t.Context(), "F1")
	_, folderErr := c.ListFolders(t.Context())
	for _, err := range []error{itemErr, folderErr} {
		if err == nil || !strings.Contains(err.Error(), "same page twice") {
			t.Errorf("repeated page was accepted: %v", err)
		}
	}
	if requests != 4 {
		t.Errorf("requests = %d, want 4", requests)
	}
}
