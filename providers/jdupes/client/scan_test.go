package client

import (
	"os"
	"testing"
)

func TestMatchesExtension(t *testing.T) {
	cases := []struct {
		path string
		exts []string
		want bool
	}{
		{"dir/a.txt", []string{"txt"}, true},
		{"dir/B.TXT", []string{"txt"}, true},
		{"dir/a.txt", []string{"TXT"}, true},
		{"dir/txt", []string{"txt"}, false},
		{"dir/.txt", []string{"txt"}, true},
		{"dir/a.tar.gz", []string{"gz"}, true},
		{"dir/a.tar.gz", []string{"tar.gz"}, false},
		{"dir/a.", []string{"txt"}, false},
		{"dir/a..txt", []string{"txt"}, true},
		{"sub.txt/noext", []string{"txt"}, false},
		{"dir/a.txt", []string{"log", "TXT"}, true},
		{"dir/a.é", []string{"é"}, true},
		{"dir/a.é", []string{"É"}, false},
	}
	for _, tc := range cases {
		if got := matchesExtension(tc.path, tc.exts); got != tc.want {
			t.Errorf("matchesExtension(%q, %v) = %t, want %t", tc.path, tc.exts, got, tc.want)
		}
	}
}

func TestHasEligibleFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, body := range map[string]string{
		"small.txt": "1",
		"big.bin":   "1234",
		".txt":      "2",
	} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	info := func(name string) os.FileInfo {
		fi, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		return fi
	}

	if (Client{Files: map[string]os.FileInfo{}}).hasEligibleFiles() {
		t.Fatal("empty files should not be eligible")
	}
	if !(Client{Files: map[string]os.FileInfo{"small.txt": info("small.txt")}, Options: []string{"-1"}}).hasEligibleFiles() {
		t.Fatal("one-file-system should not exclude eligible files")
	}
	if (Client{Files: map[string]os.FileInfo{"small.txt": info("small.txt"), "big.bin": info("big.bin")}, MinSize: 4, Extensions: []string{"txt"}}).hasEligibleFiles() {
		t.Fatal("disjoint min-size and extension should have no eligible files")
	}
	if !(Client{Files: map[string]os.FileInfo{"big.bin": info("big.bin")}, MinSize: 4}).hasEligibleFiles() {
		t.Fatal("exact min-size should be eligible")
	}
	if !(Client{Files: map[string]os.FileInfo{".txt": info(".txt")}, Extensions: []string{"TXT"}}).hasEligibleFiles() {
		t.Fatal("dotfile .txt should match TXT")
	}
}
