package monolith

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/monolith/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func usage(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.html"), "<p>a</p>")
	for name, text := range map[string]string{
		"empty.html": "\n", "cut.html": "<html><body><p>a</p><img src=",
		"old.html": "old", "a.txt": "a", "bom.html": "\xff\xfe<\x00p\x00>\x00",
		"utf16.html": `<META http-equiv="content-type" content="text/html; charset=utf-16">`, "jp.html": `<meta charset='ISO-2022-JP'>`,
	} {
		writeFile(t, filepath.Join(dir, name), text)
	}
	if err := os.Symlink(input, filepath.Join(dir, "alias.html")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "real"), 0o700); err != nil {
		t.Fatal(err)
	}
	force := flags{"force": "true"}
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		code          contract.Code
	}{
		"missing input":    {"none.html", "x.html", nil, contract.UsageInvalid},
		"folder input":     {".", "x.html", nil, contract.UsageInvalid},
		"text input":       {"a.txt", "x.html", nil, contract.UsageInvalid},
		"input path":       {"bad\xff.html", "x.html", nil, contract.UsageInvalid},
		"extension":        {"a.html", "x.pdf", nil, contract.UsageInvalid},
		"no folder":        {"a.html", "none/x.html", nil, contract.UsageInvalid},
		"input as output":  {"a.html", "a.html", force, contract.UsageInvalid},
		"link to input":    {"a.html", "alias.html", force, contract.UsageInvalid},
		"base-dir empty":   {"a.html", "x.html", flags{"base-dir": ""}, contract.UsageInvalid},
		"base-dir file":    {"a.html", "x.html", flags{"base-dir": filepath.Join(dir, "a.txt")}, contract.UsageInvalid},
		"base-dir missing": {"a.html", "x.html", flags{"base-dir": dir + "/missing/../real"}, contract.UsageInvalid},
		"base-dir url":     {"a.html", "x.html", flags{"base-dir": "https://example.com/"}, contract.UsageInvalid},
		"base-dir utf8":    {"a.html", "x.html", flags{"base-dir": "bad\xff"}, contract.UsageInvalid},
		"occupied":         {"a.html", "old.html", nil, contract.ConfirmationRequired},
		"UTF-16":           {"bom.html", "x.html", nil, client.CodeInputInvalid},
		"empty page":       {"empty.html", "x.html", nil, client.CodeInputInvalid},
		"cut page":         {"cut.html", "x.html", nil, client.CodeInputInvalid},
		"named UTF-16":     {"utf16.html", "x.html", nil, client.CodeInputInvalid},
		"ISO-2022-JP":      {"jp.html", "x.html", nil, client.CodeInputInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.input == "bad\xff.html" {
				err := os.WriteFile(filepath.Join(dir, tc.input), []byte("a"), 0o600)
				if errors.Is(err, syscall.EILSEQ) {
					t.Skip("This filesystem rejects invalid UTF-8 names (as APFS does)")
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			call := newCall(t, tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			providertest.Refuses(t, Provider, call, usage(tc.code), dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	bad, lost := usage(client.CodeInputInvalid), usage(client.CodeAssetMissing)
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	star := `<style>@font-face{src:url("data:font/woff2;base64,AA==")} *{color:red}</style>`
	for name, tc := range map[string]struct {
		script string
		flags  flags
		want   contract.Verdict
	}{
		"loop":           {`printf "\nthread 'main' (7) has overflowed its stack\n" >&2; exit 134`, nil, bad},
		"host":           {`printf "\nthread 'main' (7) panicked at src/core.rs:605:52:\ncalled \140Result::unwrap()\140 on an \140Err\140 value: ()\n" >&2; exit 101`, nil, bad},
		"address":        {`printf "\nthread 'main' (7) panicked at src/core.rs:648:69:\ncalled \140Option::unwrap()\140 on a \140None\140 value\n" >&2; exit 101`, nil, bad},
		"no HTML":        {`exec /bin/cat "$page"`, nil, bad},
		"encoding":       {answer("caf�"), nil, bad},
		"script end":     {answer(`<script>a="</SCRIPT>"</script>`, "file://DIR/end.cjs"), nil, bad},
		"unreadable":     {`printf "file:///a.html\nfile:///b%%20c.png\n\nthread 'main' (7) panicked at src/core.rs:616:57:\nunable to read file: Os { code: 13 }\n" >&2; exit 101`, nil, usage(client.CodeAssetUnreadable)},
		"missing":        {answer("", "file:///gone.png (file not found)"), nil, lost},
		"folder asset":   {answer("", "file:///usr/ (is a directory)"), nil, lost},
		"refused asset":  {answer("", "file:///usr/a.png (security error)"), nil, lost},
		"left asset":     {answer(`<embed src="b.swf">`), nil, lost},
		"output asset":   {answer("", "file://DIR/old.html"), nil, usage(contract.UsageInvalid)},
		"lost rule":      {answer(star), flags{"no-fonts": "true"}, usage(contract.UsageInvalid)},
		"other failure":  {`echo other >&2; exit 1`, nil, failed},
		"no output":      {`exit 0`, nil, failed},
		"drift":          {`echo other`, nil, failed},
		"cut":            {`/usr/bin/head -c 700 "$DATA/page.real"; exit 0`, nil, failed},
		"another policy": {`exec /bin/cat "$DATA/page.real"`, flags{"isolate": "true"}, failed},
		"kept noscript":  {answer(`<noscript><p>still wrapped</p></noscript>`), flags{"unwrap-noscript": "true"}, failed},
		"missing base":   {answer(`<p>no base</p>`), flags{"base-dir": "DIR"}, failed},
		"wrong base":     {`echo "file://$page" >&2; printf '%s\n' '<!-- Saved from local source at 2026-01-01T00:00:00Z using monolith v2.10.1 -->' '<html><head><base href="file:///wrong/"></head><body><p>x</p></body></html>'; exit 0`, flags{"base-dir": "DIR"}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			tool(t, strings.ReplaceAll(tc.script, "DIR", dir))
			writeFile(t, filepath.Join(dir, "end.cjs"), `a="</SCRIPT>"`)
			input, old := writeFile(t, filepath.Join(dir, "a.html"), "caf\xe9"), writeFile(t, filepath.Join(dir, "old.html"), "old")
			f := flags{"force": "true"}
			for k, v := range tc.flags {
				f[k] = strings.ReplaceAll(v, "DIR", dir)
			}
			providertest.Refuses(t, Provider, newCall(t, f, input, old), tc.want, dir)
			f["dry-run"] = "true"
			if v, _ := run(t, newCall(t, f, input, old)); v != tc.want {
				t.Errorf("dry run: %+v", v)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.html"), "<p>a</p>")
	output := filepath.Join(dir, "x.html")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, newCall(t, nil, input, output), want, dir)
	for _, jsonMode := range []bool{true, false} {
		for _, dry := range []string{"false", "true"} {
			var stdout bytes.Buffer
			call := newCall(t, flags{"dry-run": dry}, input, output)
			call.JSON, call.Stdout = jsonMode, &stdout
			if v, _ := run(t, call); v != want || stdout.Len() != 0 || names(t, dir) != "a.html" {
				t.Errorf("json=%t dry=%s: %+v stdout=%q files=%q", jsonMode, dry, v, stdout.String(), names(t, dir))
			}
		}
	}
}
