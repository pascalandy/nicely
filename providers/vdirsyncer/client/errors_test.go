package client

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigJSONEncoding(t *testing.T) {
	p := Pair{Root: `/tmp/pair "quoted" \back`, Extension: ".ics"}
	cfg := string(p.config())
	for _, line := range strings.Split(cfg, "\n") {
		key, val, ok := strings.Cut(line, " = ")
		if !ok {
			continue
		}
		var parsed any
		if err := json.Unmarshal([]byte(val), &parsed); err != nil {
			t.Fatalf("config key %q value %s is not valid JSON: %v", key, val, err)
		}
	}
}

func TestMalformedResponses(t *testing.T) {
	p := Pair{Root: t.TempDir(), Extension: ".ics"}
	for _, data := range []string{"{", `{"storages":[{},{}]}`, `{"storages":null}`} {
		if !errors.Is(p.verifyConfig([]byte(data)), ErrResult) {
			t.Fatalf("accepted %s", data)
		}
	}
	if err := os.Mkdir(filepath.Join(p.Root, "status"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "status/demo.collections"), []byte(`{"cache_key":"x","collections":[null]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.validCache() {
		t.Fatal("accepted a malformed mapping")
	}

	mutate := func(fn func([]byte)) []byte {
		b := minimalSQLite(4096, 1, 4096)
		fn(b)
		return b
	}
	sqliteCases := []struct {
		name string
		data []byte
		want bool
	}{
		{"valid-4096", minimalSQLite(4096, 1, 4096), true},
		{"valid-512-zero-pages", minimalSQLite(512, 0, 1024), true},
		{"valid-65536", minimalSQLite(1, 1, 65536), true},
		{"valid-wal-utf16le", mutate(func(b []byte) { b[18] = 2; b[19] = 2; binary.BigEndian.PutUint32(b[56:60], 2) }), true},
		{"valid-utf16be", mutate(func(b []byte) { binary.BigEndian.PutUint32(b[56:60], 3) }), true},
		{"too-short", []byte("SQLite format 3\x00"), false},
		{"truncated-below-page-size", minimalSQLite(4096, 1, 512), false},
		{"not-page-multiple", minimalSQLite(4096, 1, 5000), false},
		{"header-pages-mismatch", minimalSQLite(4096, 2, 4096), false},
		{"bad-page-size", minimalSQLite(3000, 1, 3000), false},
		{"bad-magic", make([]byte, 4096), false},
		{"zero-filled-header", zeroFilledSQLite(4096, 4096), false},
		{"bad-write-version", mutate(func(b []byte) { b[18] = 3 }), false},
		{"bad-read-version", mutate(func(b []byte) { b[19] = 0 }), false},
		{"bad-max-payload", mutate(func(b []byte) { b[21] = 63 }), false},
		{"bad-min-payload", mutate(func(b []byte) { b[22] = 31 }), false},
		{"bad-leaf-payload", mutate(func(b []byte) { b[23] = 33 }), false},
		{"bad-encoding-zero", mutate(func(b []byte) { binary.BigEndian.PutUint32(b[56:60], 0) }), false},
		{"bad-encoding-four", mutate(func(b []byte) { binary.BigEndian.PutUint32(b[56:60], 4) }), false},
	}
	for _, tc := range sqliteCases {
		path := filepath.Join(p.Root, "status", tc.name+".items")
		if err := os.WriteFile(path, tc.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := validSQLiteFile(path); got != tc.want {
			t.Errorf("validSQLiteFile(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMetadataOnBothSides(t *testing.T) {
	p := Pair{Root: t.TempDir()}
	meta := map[string]string{"displayname": "Agenda", "color": "#ff0000", "description": "Work"}
	for _, side := range []string{"left", "right"} {
		dir := filepath.Join(p.Root, side)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if p.matchesMetadata(meta) {
			t.Fatal("accepted missing metadata")
		}
		for k, v := range meta {
			if err := os.WriteFile(filepath.Join(dir, k), []byte(v+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !p.matchesMetadata(meta) {
		t.Fatal("rejected synchronized metadata")
	}
	// None sentinel matches absent metadata key.
	if err := os.WriteFile(filepath.Join(p.Root, "left", "color"), []byte("None"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.Root, "right", "color")); err != nil {
		t.Fatal(err)
	}
	delete(meta, "color")
	if !p.matchesMetadata(meta) {
		t.Fatal("rejected None sentinel matching absent key")
	}
}

func TestStderrMapping(t *testing.T) {
	cases := []struct {
		name   string
		verb   string
		exit   int
		stderr string
		want   error
	}{
		{"sync-item-conflict", "sync", 1, "Syncing demo\nerror: demo: One item changed on both sides. Resolve this conflict manually.\n", ErrConflict},
		{"sync-ident-conflict", "sync", 1, "error: demo: Storage \"left\" contains multiple items with the same UID or even content.\n", ErrConflict},
		{"metasync-displayname-conflict", "metasync", 1, "Metasyncing demo\nerror: Unknown error occurred for demo: displayname\n", ErrConflict},
		{"metasync-color-conflict", "metasync", 1, "Metasyncing demo\nerror: Unknown error occurred for demo: color\n", ErrConflict},
		{"metasync-description-conflict", "metasync", 1, "Metasyncing demo\nerror: Unknown error occurred for demo: description\n", ErrConflict},
		{"sync-mass-delete", "sync", 1, "error: demo: Storage \"left\" was completely emptied.\n", ErrResult},
		{"unmatched-nonzero", "discover", 1, "something unexpected\n", ErrResult},
		{"exit0-error-line", "sync", 0, "Syncing demo\nerror: silent failure\n", ErrResult},
		{"exit0-critical-line", "metasync", 0, "critical: fatal issue\n", ErrResult},
		{"exit0-normal", "sync", 0, "Syncing demo\nwarning: minor notice\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapProcessResult(tc.verb, tc.exit, []byte(tc.stderr))
			if !errors.Is(got, tc.want) {
				t.Fatalf("mapProcessResult(%s, %d) = %v, want %v", tc.verb, tc.exit, got, tc.want)
			}
		})
	}
}
