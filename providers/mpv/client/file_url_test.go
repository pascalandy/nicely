package client

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestLocalURLIdentity(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, name := range []string{"a b+#?.mkv", "file:literal", "bad%xx name", "plain"} {
		if err := os.WriteFile(name, []byte("media"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("localhost", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link("plain", "localhost/linked"); err != nil {
		t.Fatal(err)
	}
	encoded := (&url.URL{Scheme: "file", Path: dir + "/a b+#?.mkv"}).String()
	for _, tc := range []struct {
		input, output string
		same          bool
	}{
		{encoded, "a b+#?.mkv", true},
		{strings.Replace(encoded, "file://", "FILE://", 1), "a b+#?.mkv", true},
		{"file://" + dir + "/a%20b+#?.mkv", "a b+#?.mkv", true},
		{"file://" + dir + "%2fplain", "plain", true},
		{"file://localhost" + dir + "/plain", "plain", true},
		{"file://localhost/linked", "plain", true},
		{"file://./plain", "plain", true},
		{"file://bad%xx%20name", "bad%xx name", true},
		{"file://plain%00extra", "plain", true},
		{"file:literal", "file:literal", true},
		{"file:plain", "plain", false},
		{"https://localhost" + dir + "/plain", "plain", false},
		{encoded, "plain", false},
	} {
		err := ValidateDistinctPaths(tc.input, tc.output, "output")
		if isUsage(err) != tc.same {
			t.Errorf("%s vs %s: %v, same=%t", tc.input, tc.output, err, tc.same)
		}
	}
}

func TestFrameURLCollision(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/00000001.png"
	if err := os.WriteFile(path, []byte("animation"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := `#!/bin/sh
for arg;do case "$arg" in --vo-image-outdir=*) echo frame > "${arg#*=}/00000001.png";; esac;done
echo 'Exiting... (End of file)'
`
	if err := os.WriteFile(bin+"/mpv", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	_, err := NewDirect().ExtractFrames(t.Context(), FrameExtractReq{Input: "file://" + path, OutputDir: dir, Force: true})
	if !isUsage(err) {
		t.Errorf("expected usage error, got %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "animation" {
		t.Fatalf("input changed %q %v", b, err)
	}
}

// Real mpv 0.42 opens the literal name first, then the name with the second escape decoded.
func TestLocalInputOverlappingEscape(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a%A.mkv", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := localInput("file://a%%41.mkv"); got != "a%A.mkv" {
		t.Errorf("without the literal name, got %q", got)
	}
	if err := os.WriteFile("a%%41.mkv", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := localInput("file://a%%41.mkv"); got != "a%%41.mkv" {
		t.Errorf("with both names, got %q", got)
	}
}
