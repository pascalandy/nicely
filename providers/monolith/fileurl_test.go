package monolith

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestLocalFileURL(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a b%20.html"), "<p>test</p>")
	output := filepath.Join(dir, "out.html")
	path := dir + "/a%20b%2520.html"
	tool(t, `[ "$page" = '`+input+`' ] || exit 9`)
	for _, prefix := range []string{"file://", "FILE://LOCALHOST"} {
		v, plan := run(t, newCall(t, flags{"dry-run": "true"}, prefix+path, output))
		if v.Exit != 0 || plan["overwrite"] != false || names(t, dir) != "a b%20.html" {
			t.Fatalf("%s: %+v %v", prefix, v, plan)
		}
	}
	v, _ := run(t, newCall(t, nil, "file://"+path, output))
	if v.Exit != 0 {
		t.Fatal(v)
	}
	v, _ = run(t, newCall(t, flags{"force": "true"}, "file://"+path, input))
	if v.Lead != contract.UsageInvalid || v.Exit != contract.ExitUsage {
		t.Fatal(v)
	}
}

func TestRefuseFileAuthority(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "page.html"), "<p>test</p>")
	tool(t, "exit 9")
	for _, raw := range []string{
		"file://example.com" + path,
		"file://user@localhost" + path,
		"file://localhost:80" + path,
		"file://localhost:" + path,
		"file:///" + path,
		"file:///%2fhost/page.html",
		"file://" + path + "?",
		"file://" + path + "#",
		"file:///%zz.html",
		"file:///%00.html",
		"file:///%5Chost/page.html",
		"https://example.com" + path,
	} {
		out := save(t.Context(), newCall(t, nil, raw, filepath.Join(t.TempDir(), "out.html")))
		v := registry(t).Decide(out)
		if v.Lead != contract.UsageInvalid || v.Exit != contract.ExitUsage || len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Hint, "file:///") {
			t.Errorf("%s: %+v", raw, v)
		}
	}
}
