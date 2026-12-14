package fixtures

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLiveFixtures(t *testing.T) {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 for the five reference tools")
	}
	for _, c := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"jq", liveJQ}, {"rg", liveRG}, {"magick", liveImage}, {"qpdf", livePDF}, {"curl", liveCurl},
	} {
		done := false
		t.Run(c.name, func(t *testing.T) {
			version := run(t, "", c.name, "--version")
			requireSuccess(t, version)
			line, _, _ := strings.Cut(version.Out, "\n")
			t.Log(line)
			c.run(t)
			done = true
		})
		if !done {
			t.Errorf("%s did not complete", c.name)
		}
	}
}

func run(t *testing.T, input, tool string, args ...string) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH"), "MISE_OFFLINE=1", "LC_ALL=C"}
	cmd.Dir = t.TempDir()
	cmd.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() < 0) {
		t.Fatal(err)
	}
	return Result{cmd.ProcessState.ExitCode(), string(out), stderr.String()}
}

func requireSuccess(t *testing.T, r Result) {
	t.Helper()
	if r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, r.Err)
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func reject(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("accepted the negative control")
	}
}

func liveJQ(t *testing.T) {
	filter := `try (fromjson | map(.id)) catch ({code:"invalid_json", message:.} | halt_error(5))`
	bad := run(t, Truncated, "jq", "-Rsc", filter)
	check(t, CheckJQ(run(t, List, "jq", "-Rsc", filter), bad))
	reject(t, CheckJQ(run(t, List, "jq", "-c", "map(.id) | reverse"), bad))
}

func liveRG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.txt")
	check(t, os.WriteFile(path, []byte(Text), 0o600))
	search := func(pattern string) Result { return run(t, "", "rg", "--no-config", pattern, path) }
	match, miss, invalid := search("star"), search("planet"), search("[")
	check(t, CheckRG(match, miss, invalid))
	reject(t, CheckRG(search("moon"), miss, invalid))
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	check(t, err)
	return data
}

func liveImage(t *testing.T) {
	src, err := JPEG()
	check(t, err)
	path := filepath.Join(t.TempDir(), "target.webp")
	// The reference driver owns dry run and exclusive creation. ImageMagick alone can replace a file.
	convert := func(dry bool) error {
		if dry {
			requireSuccess(t, run(t, string(src), "magick", "jpeg:-", "null:"))
			return nil
		}
		result := run(t, string(src), "magick", "jpeg:-", "webp:-")
		requireSuccess(t, result)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(result.Out)
		check(t, f.Close())
		return err
	}
	check(t, convert(false))
	webp := read(t, path)
	decode := func(data []byte) Result {
		return run(t, string(data), "magick", "-regard-warnings", "+ping", "-", "-format", "%m %wx%h", "info:")
	}
	before := []byte("keep this destination")
	check(t, os.WriteFile(path, before, 0o600))
	check(t, convert(true))
	dry := read(t, path)
	refused := errors.Is(convert(false), os.ErrExist)
	after := read(t, path)
	check(t, CheckImage(decode(webp), before, dry, after, refused))
	reject(t, CheckImage(decode(src), before, dry, after, refused))
}

func livePDF(t *testing.T) {
	dir := t.TempDir()
	input, output, alias := filepath.Join(dir, "input.pdf"), filepath.Join(dir, "output.pdf"), filepath.Join(dir, "alias.pdf")
	original := PDF()
	check(t, os.WriteFile(input, original, 0o600))
	extract := func(out string) Result { return run(t, "", "qpdf", input, "--pages", ".", "3,1", "--", out) }
	requireSuccess(t, extract(output))
	valid := run(t, "", "qpdf", "--check", output)
	data := run(t, "", "qpdf", "--json", "--json-key=pages", "--json-key=qpdf", "--json-stream-data=inline", output)
	requireSuccess(t, data)
	pages, err := PDFPages([]byte(data.Out))
	check(t, err)
	check(t, os.Symlink(input, alias))
	aliased := extract(alias)
	refused := aliased.Exit == 2 && strings.Contains(aliased.Err, "same")
	after := read(t, input)
	check(t, CheckPDF(valid.Exit, pages, original, after, refused))
	slices.Reverse(pages)
	reject(t, CheckPDF(valid.Exit, pages, original, after, refused))
}

func liveCurl(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(Service))
	defer server.Close()
	get := func(path string) Result {
		return run(t, "", "curl", "-q", "--noproxy", "*", "-sS", "--fail-with-body", "-w", "\n%{http_code}", server.URL+path)
	}
	first := get("/page/1")
	var page struct{ Next string }
	body, _, _ := strings.Cut(first.Out, "\n")
	check(t, json.Unmarshal([]byte(body), &page))
	if page.Next != "/page/2" {
		t.Fatal("missing second page")
	}
	second, auth, limited := get(page.Next), get("/auth"), get("/limited")
	check(t, CheckCurl(first, second, auth, limited))
	reject(t, CheckCurl(first, second, limited, auth))
}
