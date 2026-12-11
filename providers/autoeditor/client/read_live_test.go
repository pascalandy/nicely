package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiveClientRead(t *testing.T) {
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live client read")
	}
	c := NewDirect()
	got, err := c.InfoFormats(t.Context(), "encoders", "mp4")
	if err != nil {
		t.Fatalf("InfoFormats failed: %v", err)
	}
	if len(got.Video) == 0 || len(got.Audio) == 0 {
		t.Fatalf("expected non-empty mp4 encoders, got %+v", got)
	}
	// Verify cache list answers cleanly against an isolated TMPDIR.
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "ae-tmp"))
	if err := os.MkdirAll(os.Getenv("TMPDIR"), 0o700); err != nil {
		t.Fatal(err)
	}
	cache, err := c.CacheList(t.Context())
	if err != nil {
		t.Fatalf("CacheList failed: %v", err)
	}
	if cache.TotalBytes != 0 || len(cache.Entries) != 0 {
		t.Fatalf("expected empty isolated cache, got %+v", cache)
	}
}
