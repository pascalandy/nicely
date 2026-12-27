package shotscraper

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, f flags, l lists, input, output string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	return provider.Call{Path: "shotscraper html", Args: []string{input, output}, Flags: f, Lists: l, JSON: true, Printer: bundle.Printer("en")}
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

type (
	flags = map[string]string
	lists = map[string][]string
)

func tool(t *testing.T, script string) {
	old := browser
	t.Cleanup(func() { browser = old })
	browser.Disconnected = func() bool { return true }
	dir := t.TempDir()
	fake := `#!/bin/sh
if [ "$1" = --version ]; then echo "shot-scraper, version 1.12"; exit 0; fi
[ "$PLAYWRIGHT_BROWSERS_PATH" = 0 ] || exit 1
prev=; for arg; do if [ "$prev" = -o ]; then last=$arg; break; fi; prev=$arg; done
`
	if err := os.WriteFile(dir+"/shot-scraper", []byte(fake+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestRefusals(t *testing.T) {
	tool(t, "exit 1")
	d := t.TempDir()
	in := writeFile(t, d+"/in.html", "<p>ok")
	old := writeFile(t, d+"/old", "old")
	for _, v := range []string{"shot", "crop", "javascript", "html", "accessibility", "pdf", "har", "extract", "requests", "multi", "video"} {
		for _, tc := range []struct {
			i, o string
			code contract.Code
		}{
			{in, old, contract.ConfirmationRequired},
			{in, in, contract.UsageInvalid},
			{d + "/missing/../in.html", old, contract.UsageInvalid},
			{"https://example.invalid/in.html", old, contract.UsageInvalid},
			{writeFile(t, d+"/bad.html", "\x00"), d + "/new", contract.UsageInvalid},
			{writeFile(t, d+"/page.txt", "<p>ok"), d + "/new", contract.UsageInvalid},
			{writeFile(t, d+"/empty.html", ""), d + "/new", contract.UsageInvalid},
			{writeFile(t, d+"/whitespace.htm", " \t\r\n"), d + "/new", contract.UsageInvalid},
			{in, "-", contract.UsageInvalid},
			{in, d + "/missing-parent/output", contract.UsageInvalid},
			{in, d, contract.UsageInvalid},
		} {
			c := newCall(t, nil, nil, tc.i, tc.o)
			c.Path = "shotscraper " + v
			if v == "javascript" || v == "crop" {
				c.Args = append(c.Args, "body")
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, d)
		}
	}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, newCall(t, nil, nil, in, d+"/new"), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, d)
}

func TestBroken(t *testing.T) {
	for _, script := range []string{"echo unknown >&2; exit 1", `echo cut > "$last"`} {
		tool(t, script)
		for _, v := range []string{"shot", "crop", "javascript", "html", "accessibility", "pdf", "har", "extract", "requests", "multi", "video"} {
			d := t.TempDir()
			c := newCall(t, flags{"force": "true"}, nil, writeFile(t, d+"/in.html", "x"), writeFile(t, d+"/old", "old"))
			c.Path = "shotscraper " + v
			if v == "javascript" || v == "crop" {
				c.Args = append(c.Args, "body")
			}
			if got := registry(t).Decide(handle(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
				t.Fatal(got)
			}
			if b, _ := os.ReadFile(d + "/old"); string(b) != "old" {
				t.Fatal("output changed")
			}
		}
	}
}

func TestText(t *testing.T) {
	tool(t, "echo '<html><body>final</body></html>' > \"$last\"")
	t.Chdir(t.TempDir())
	c := newCall(t, nil, nil, writeFile(t, "-in.htm", "x"), "-out.html")
	for _, dry := range []string{"true", "false"} {
		var b bytes.Buffer
		c.JSON = false
		c.Stdout = &b
		c.Flags["dry-run"] = dry
		if got := registry(t).Decide(handle(t.Context(), c)); got.Exit != 0 || !strings.Contains(b.String(), "-out.html") {
			t.Fatal(got, b.String())
		}
	}
	if b, _ := os.ReadFile("-out.html"); string(b) != "<html><body>final</body></html>\n" {
		t.Fatal(string(b))
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x.pdf"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, flags{"force": "true"}, nil, writeFile(t, filepath.Join(dir, "a.html"), "<p>"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return handle(ctx, call)
		})
	}
}

func TestPublication(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(d+"/real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(d+"/real/sub", d+"/link"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, d+"/real/in.html", "<body>ok")
	c := newCall(t, nil, nil, d+"/link/../in.html", d+"/page.html")
	tool(t, `for last; do :; done
case "$2" in */real/in.html) echo '<html><body>ok</body></html>' > "$last";; *) exit 1;; esac`)
	mask := syscall.Umask(0o077)
	defer syscall.Umask(mask)
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		if got := registry(t).Decide(handle(t.Context(), c)); got.Exit != 0 {
			t.Fatal(got)
		}
	}
	info, err := os.Stat(c.Args[1])
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
	c.Args[1] = d + "/race.html"
	tool(t, "echo other > '"+c.Args[1]+"'\necho '<html><body>ok</body></html>' > \"$last\"")
	if got := registry(t).Decide(handle(t.Context(), c)); got.Lead != contract.ConfirmationRequired {
		t.Fatal(got)
	}
	if b, _ := os.ReadFile(c.Args[1]); string(b) != "other\n" {
		t.Fatal(string(b))
	}
	if files, _ := filepath.Glob(d + "/.ncly-*"); len(files) != 0 {
		t.Fatal(files)
	}
}

func TestNetworkAndCode(t *testing.T) {
	tool(t, "exit 1")
	dir := t.TempDir()
	c := newCall(t, nil, nil, writeFile(t, dir+"/page.html", "<body>ok"), dir+"/out")
	for _, cmd := range []string{"javascript", "crop"} {
		c.Path = "shotscraper " + cmd
		c.Args = append(c.Args[:2], "  ")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
	c.Path = "shotscraper html"
	c.Args = c.Args[:2]
	browser.Disconnected = func() bool { return false }
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
}

func TestMissingEncoder(t *testing.T) {
	tool(t, "exit 1")
	dir := t.TempDir()
	c := newCall(t, nil, nil, writeFile(t, dir+"/page.html", "<body>ok"), dir+"/out")
	c.Path = "shotscraper mp4"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}
