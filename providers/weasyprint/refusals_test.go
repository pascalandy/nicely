package weasyprint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/weasyprint/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	in := func(name string) string { return dir + "/" + name }
	input := writeFile(t, in("a.html"), "<p>")
	for name, text := range map[string]string{"s.css": "p{}", "note.txt": "note\n", "old.pdf": "old", "empty.html": "", "bad.html": "a\x00b"} {
		writeFile(t, in(name), text)
	}
	if err := os.Symlink(input, in("alias.pdf")); err != nil {
		t.Fatal(err)
	}
	usage, force := contract.UsageInvalid, flags{"force": "true"}
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		lists         lists
		code          contract.Code
	}{
		"missing input":        {in("none.html"), in("x.pdf"), nil, nil, usage},
		"folder input":         {dir, in("x.pdf"), nil, nil, usage},
		"web input":            {"http://example.com/", in("x.pdf"), nil, nil, usage},
		"stdin":                {"-", in("x.pdf"), nil, nil, usage},
		"no stylesheet":        {input, in("x.pdf"), nil, lists{"stylesheet": {in("none.css")}}, usage},
		"web stylesheet":       {input, in("x.pdf"), nil, lists{"stylesheet": {"https://example.com/a.css"}}, usage},
		"no attachment":        {input, in("x.pdf"), nil, lists{"attachment": {in("none")}}, usage},
		"web attachment":       {input, in("x.pdf"), nil, lists{"attachment": {"https://example.com/a"}}, usage},
		"variant":              {input, in("x.pdf"), flags{"pdf-variant": "debug"}, nil, usage},
		"attachment in A-1":    {input, in("x.pdf"), flags{"pdf-variant": "pdf/a-1b"}, lists{"attachment": {in("old.pdf")}}, usage},
		"text in A-2":          {input, in("x.pdf"), flags{"pdf-variant": "pdf/a-2b"}, lists{"attachment": {in("note.txt")}}, usage},
		"no folder":            {input, in("none/x.pdf"), nil, nil, usage},
		"folder output":        {input, dir + "/", force, nil, usage},
		"input as output":      {input, input, force, nil, usage},
		"link to input":        {input, in("alias.pdf"), force, nil, usage},
		"stylesheet as output": {input, in("s.css"), force, lists{"stylesheet": {in("s.css")}}, usage},
		"attachment as output": {input, in("note.txt"), force, lists{"attachment": {in("note.txt")}}, usage},
		"occupied":             {input, in("old.pdf"), nil, nil, contract.ConfirmationRequired},
		"empty page":           {in("empty.html"), in("x.pdf"), nil, nil, client.CodeInputInvalid},
		"no page":              {in("bad.html"), in("x.pdf"), nil, nil, client.CodeInputInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.flags, tc.lists, tc.input, tc.output), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	missing := contract.Verdict{Lead: client.CodeResourceMissing, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		script string
		flags  flags
		want   contract.Verdict
	}{
		"deep":          {`printf 'Traceback:\nRecursionError: maximum\n' >&2; exit 1`, nil, bad},
		"missing":       {`echo "ERROR: Failed to load image at 'a': gone" >&2`, nil, missing},
		"dropped":       {`name=dropped`, flags{"pdf-variant": "pdf/a-1b"}, missing},
		"remote":        {`echo "ERROR: Failed to load image at 'http://a': ValueError: URI uses disallowed protocol: http://a" >&2`, nil, contract.Verdict{Lead: client.CodeResourceRemote, Exit: contract.ExitUsage}},
		"accessibility": {`echo 'ERROR: Missing required "lang" attribute at the root' >&2`, flags{"pdf-variant": "pdf/ua-1"}, bad},
		"button":        {`name=button`, flags{"pdf-forms": "true"}, bad},
		"traceback":     {`printf 'Traceback:\nTypeError: x\n' >&2; exit 1`, nil, failed},
		"no file":       {`exit 0`, nil, failed},
		"empty":         {`: > "$out"; exit 0`, nil, failed},
		"cut":           {`/usr/bin/head -c 500 "$DATA/$name.pdf.real" > "$out"; exit 0`, nil, failed},
		"drift":         {`echo other > "$out"; exit 0`, nil, failed},
		"no tags":       {`name=blank`, flags{"pdf-tags": "true"}, failed},
		"other variant": {`name=blank`, flags{"pdf-variant": "pdf/a-3b"}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			f := flags{"force": "true"}
			for name, value := range tc.flags {
				f[name] = value
			}
			input, old := writeFile(t, filepath.Join(dir, "a.html"), "<p>"), writeFile(t, filepath.Join(dir, "x.pdf"), "old")
			providertest.Refuses(t, Provider, newCall(t, f, nil, input, old), tc.want, dir)
		})
	}
	t.Run("lost attachment", func(t *testing.T) {
		tool(t, `name=blank`)
		dir := t.TempDir()
		input, note := writeFile(t, filepath.Join(dir, "a.html"), "<p>"), writeFile(t, filepath.Join(dir, "note.txt"), "note\n")
		providertest.Refuses(t, Provider, newCall(t, nil, lists{"attachment": {note}}, input, filepath.Join(dir, "x.pdf")), failed, dir)
	})
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.html"), "<p>")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, newCall(t, nil, nil, input, filepath.Join(dir, "x.pdf")), want, dir)
}
