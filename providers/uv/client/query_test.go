package client

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func TestTreeUpdates(t *testing.T) {
	got, ok := annotate("root v2\n├── demo v1.0\n├── my-demo v1.0\n└── demo v1.01", "demo", "1.0", "2")
	if !ok || got != "root v2\n├── demo v1.0 (latest: v2)\n├── my-demo v1.0\n└── demo v1.01" {
		t.Fatal(got)
	}
}

func TestToolUpdates(t *testing.T) {
	if !validToolList("demo v1.0\n- example", "", 1) || validToolList("", "", 1) {
		t.Fatal("installed tool inventory")
	}
	for _, tc := range []struct {
		stdout, stderr string
		size, want     int
	}{
		{"", "", 1, 0}, {"demo v1.0 [latest: 2.0]\n- example", "", 1, 1}, {"", "No tools installed", 0, 0},
	} {
		text, count, issue := toolUpdates(provider.Call{}, wrap.Ended{Stdout: []byte(tc.stdout), Stderr: []byte(tc.stderr)}, tc.size)
		if issue != nil || count != tc.want || text == "" {
			t.Fatalf("%+v: %s %d", tc, text, count)
		}
	}
}

func TestCopyToolMetadataOnly(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	site := "/lib/python3.14/site-packages"
	for _, dir := range []string{src + site + "/demo-1.dist-info", dst + site, src + "/bin"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"/uv-receipt.toml", site + "/demo-1.dist-info/METADATA", site + "/startup.pth", "/bin/python"} {
		if err := os.WriteFile(src+file, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !copyToolInfo(src, dst) {
		t.Fatal("metadata copy")
	}
	for _, path := range []string{src + "/.lock", dst + "/bin/python", dst + site + "/startup.pth"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
}
