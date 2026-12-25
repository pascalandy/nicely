package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBoxes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.heic")
	const kind, long = "\x00\x00\x00\x0cftypheic", "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x12ab"
	for _, tc := range []struct {
		name, data string
		whole      bool
	}{
		{"boxes", kind + "\x00\x00\x00\x0amdatab", true},
		{"long size", kind + long, true},
		{"no size", kind + "\x00\x00\x00\x00mdatabcdef", true},
		{"another kind", "\x89PNG\r\n\x1a\n", true},
		{"empty", "", true},
		{"cut box", kind + "\x00\x00\x00\x0amdata", false},
		{"cut long box", kind + long[:17], false},
		{"cut head", kind + "\x00\x00\x00", false},
		{"cut long head", kind + long[:12], false},
		{"bytes after the last box", kind + "junk", false},
		{"small size", kind + "\x00\x00\x00\x07mdat", false},
		{"small long size", kind + "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x08", false},
		{"negative long size", kind + "\x00\x00\x00\x01mdat\xff\x00\x00\x00\x00\x00\x00\x00", false},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
			t.Fatal(err)
		}
		var bad *ImageError
		if err := checkBoxes(path); (err == nil) != tc.whole || err != nil && (!errors.As(err, &bad) || bad.Cause != "damaged") {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
