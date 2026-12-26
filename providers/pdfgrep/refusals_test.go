package pdfgrep

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/pdfgrep/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func refuses(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	before := tree(t, dir)
	if v, data := run(t, call); v != want || data != nil {
		t.Errorf("%s: got %+v %v, want %+v", call.Path, v, data, want)
	}
	if after := tree(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("%s changed the folder: %v", call.Path, after)
	}
}

func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		found[path] = entry.Type().String()
		if entry.Type().IsRegular() {
			data, err := os.ReadFile(path)
			found[path] += string(data)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestRefusals(t *testing.T) {
	dir := files(t)
	if err := os.Mkdir("pipes", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo("pipes/p.PDF", 0o600); err != nil {
		t.Fatal(err)
	}
	tool(t, "exit 0")
	for name, tc := range map[string]struct {
		flags flags
		lists map[string][]string
		args  []string
	}{
		"missing file":       {nil, nil, []string{"x", "none.pdf"}},
		"parent of none":     {nil, nil, []string{"x", "none/../a.pdf"}},
		"missing folder":     {flags{"recursive": "true"}, nil, []string{"x", "none"}},
		"folder":             {nil, nil, []string{"x", "docs"}},
		"line break in name": {nil, nil, []string{"x", "a\nb.pdf"}},
		"empty pattern":      {nil, nil, []string{"", "a.pdf"}},
		"empty also":         {nil, map[string][]string{"also": {""}}, []string{"x", "a.pdf"}},
		"blank fixed line":   {flags{"fixed-strings": "true"}, nil, []string{"x\n", "a.pdf"}},
		"no pattern file":    {flags{"pattern-file": "none"}, nil, []string{"x", "a.pdf"}},
		"NUL in a pattern":   {flags{"pattern-file": "nul"}, nil, []string{"x", "a.pdf"}},
		"no page list":       {flags{"pages": ""}, nil, []string{"x", "a.pdf"}},
		"no file name":       {flags{"pattern-file": ""}, nil, []string{"x", "a.pdf"}},
		"no number":          {flags{"max-count": ""}, nil, []string{"x", "a.pdf"}},
		"no lines before":    {flags{"before": ""}, nil, []string{"x", "a.pdf"}},
		"no lines after":     {flags{"after": ""}, nil, []string{"x", "a.pdf"}},
		"pipe in a folder":   {flags{"recursive": "true"}, nil, []string{"x", "pipes"}},
		"blank line":         {flags{"pattern-file": "blank"}, nil, []string{"x", "a.pdf"}},
		"CRLF":               {flags{"pattern-file": "crlf"}, nil, []string{"x", "a.pdf"}},
		"empty pattern file": {flags{"pattern-file": "empty"}, nil, []string{"x", "a.pdf"}},
		"large pattern file": {flags{"pattern-file": "large"}, nil, []string{"x", "a.pdf"}},
		"include alone":      {nil, map[string][]string{"include": {"*"}}, []string{"x", "a.pdf"}},
		"glob with a slash":  {flags{"recursive": "true"}, map[string][]string{"exclude": {"sub/*"}}, []string{"x", "docs"}},
		"max count 0":        {flags{"max-count": "0"}, nil, []string{"x", "a.pdf"}},
		"huge max count":     {flags{"max-count": "2147483648"}, nil, []string{"x", "a.pdf"}},
		"negative before":    {flags{"before": "-1"}, nil, []string{"x", "a.pdf"}},
		"huge after":         {flags{"after": "10001"}, nil, []string{"x", "a.pdf"}},
		"labels and context": {flags{"page-labels": "true", "after": "1"}, nil, []string{"x", "a.pdf"}},
		"page 0":             {flags{"pages": "0"}, nil, []string{"x", "a.pdf"}},
		"open range":         {flags{"pages": "1-"}, nil, []string{"x", "a.pdf"}},
		"reversed range":     {flags{"pages": "2-1"}, nil, []string{"x", "a.pdf"}},
		"huge page":          {flags{"pages": "1,10000000"}, nil, []string{"x", "a.pdf"}},
	} {
		t.Run(name, func(t *testing.T) {
			refuses(t, newCall(t, "search", tc.flags, tc.lists, tc.args...), contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolFailures(t *testing.T) {
	dir := files(t)
	document := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	pattern := contract.Verdict{Lead: client.CodePatternInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		verb, script string
		want         contract.Verdict
	}{
		"damaged file":        {"search", `echo 'pdfgrep: Could not open a.pdf' >&2; exit 2`, document},
		"damaged after found": {"count", `printf 'a.pdf\0001\n'; echo 'pdfgrep: Could not open ./-c.pdf' >&2; exit 2`, document},
		"damaged with check":  {"check", `echo 'pdfgrep: Could not open a.pdf' >&2; exit 0`, document},
		"cut file":            {"search", `echo 'pdfgrep: File does not contain text: a.pdf' >&2; exit 1`, document},
		"missing count":       {"count", `printf 'a.pdf\0003\n'`, failed},
		"count 0 of a page":   {"pages", `printf 'a.pdf\0001\0370\n'; exit 1`, failed},
		"unknown file":        {"search", `echo 'pdfgrep: Could not open z.pdf' >&2; exit 2`, failed},
		"bad pattern":         {"search", `echo 'pdfgrep: Unmatched ( or \(' >&2; exit 2`, pattern},
		"bad PCRE":            {"files", `printf 'pdfgrep: (\npdfgrep:  ^\npdfgrep: Error compiling PCRE pattern: missing\n' >&2; exit 2`, pattern},
		"other error":         {"search", `echo 'pdfgrep: UNAC support disabled at compile time!' >&2; exit 2`, failed},
		"crash":               {"search", `exit 134`, failed},
		"own 75":              {"search", `exit 75`, failed},
		"unknown warning":     {"search", `echo 'pdfgrep: odd' >&2; exit 1`, failed},
		"foreign warning":     {"search", `echo odd >&2; exit 1`, failed},
		"no page number":      {"search", `echo 'pdfgrep: Could not search in page x of a.pdf' >&2; exit 1`, failed},
		"cut line":            {"search", `printf 'a.pdf\0001\037One'`, failed},
		"no output":           {"search", `exit 0`, failed},
		"match with exit 1":   {"search", `printf 'a.pdf\0001\037One\n'; exit 1`, failed},
		"no file name":        {"search", `echo One`, failed},
		"foreign file":        {"search", `printf 'z.pdf\0001\037One\n'`, failed},
		"no page":             {"search", `printf 'a.pdf\000One\n'`, failed},
		"context unasked":     {"search", `printf 'a.pdf\0001-One\n'`, failed},
		"cut count":           {"count", `printf 'a.pdf\0001'`, failed},
		"no count":            {"count", `printf 'a.pdf\000x\n'`, failed},
		"no page of a count":  {"pages", `printf 'a.pdf\0001\n'`, failed},
		"page 0 of a count":   {"pages", `printf 'a.pdf\0000\0371\n'`, failed},
		"cut name":            {"files", `printf a.pdf`, failed},
		"output of check":     {"check", `echo One`, failed},
		"check disagrees":     {"check", `case "$all" in *' -c '*) printf 'a.pdf\0001\n';; *) exit 1;; esac`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			refuses(t, newCall(t, tc.verb, nil, nil, "x", "a.pdf", "-c.pdf"), tc.want, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	dir := files(t)
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		call := newCall(t, strings.TrimPrefix(path, "pdfgrep "), nil, nil, "x", "a.pdf")
		refuses(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
}

func TestCancel(t *testing.T) {
	dir := files(t)
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "search", nil, nil, "x", "a.pdf")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return search(ctx, call)
		})
	}
}

// TestAmbiguousLines gives lines that hold the separator twice, or a context that disagrees with the exact search.
func TestAmbiguousLines(t *testing.T) {
	dir := files(t)
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	tool(t, `printf 'a.pdf\000A\037\037alpha\n'`)
	refuses(t, newCall(t, "matches", flags{"page-labels": "true"}, nil, "x", "a.pdf"), failed, dir)
	for _, plain := range []string{`a.pdf\0001\037Other\n`, `a.pdf\0001\037One\na.pdf\0001\037One\n`} {
		tool(t, `case "$all" in *' -A 1'*) printf 'a.pdf\0001\037One\n' ;; *) printf '`+plain+`' ;; esac`)
		refuses(t, newCall(t, "search", flags{"after": "1"}, nil, "x", "a.pdf"), failed, dir)
	}
}
