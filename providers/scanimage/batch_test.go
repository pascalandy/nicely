package scanimage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/scanimage/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestBatchPaths(t *testing.T) {
	tool(t, "")
	t.Chdir(t.TempDir())
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link")); err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{"link/../b.png", "link/-c.png"} {
		if v, _ := run(t, newCall(t, "batch", flags{"count": "2"}, nil, output)); v.Exit != 0 {
			t.Errorf("%s: %+v", output, v)
		}
	}
	if got := names(t, "real"); got != "b-001.png b-002.png deep" {
		t.Errorf("link/..: %s", got)
	}
	if got := names(t, "real/deep"); got != "-c-001.png -c-002.png" {
		t.Errorf("link: %s", got)
	}
	bad := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, newCall(t, "batch", flags{"count": "1"}, nil, "none/../b.png"), bad, ".")
}

// Another program writes one page while the scanner works. Its file and every other page stay.
func TestBatchCompetingWriter(t *testing.T) {
	for _, old := range []string{"", "old"} {
		for _, page := range []string{"p-001.png", "p-002.png"} {
			dir := t.TempDir()
			target := filepath.Join(dir, page)
			if old != "" {
				writeFile(t, target, old)
			}
			tool(t, `if [ "$mode" = batch ]; then echo other > '`+target+`'; fi`)
			call := newCall(t, "batch", flags{"count": "2", "force": "true"}, nil, filepath.Join(dir, "p.png"))
			out := Provider.Handlers[call.Path](t.Context(), call)
			v, data := registry(t).Decide(out), out.Data.(fields)
			if !strings.Contains(out.Errors[0].Message, "after 1 saved page.") || v.Lead != client.CodeBatchIncomplete || names(t, dir) != "p-001.png p-002.png" || data["pages"] != 1 {
				t.Errorf("%s, %q: %+v %v, %s", page, old, v, data, names(t, dir))
			}
			if raw, _ := os.ReadFile(target); string(raw) != "other\n" {
				t.Errorf("%s, %q: the other writer lost its file", page, old)
			}
		}
	}
}

// A batch that stops keeps its pages in the answer, and the hint has the whole path.
func TestIncompleteAnswer(t *testing.T) {
	tool(t, "")
	dir := filepath.Join(t.TempDir(), strings.Repeat("long", 30))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	call := newCall(t, "batch", flags{"count": "3"}, nil, filepath.Join(dir, "p.png"))
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(fields)
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Hint, filepath.Join(dir, "p-002.png")+`"`) {
		t.Errorf("%+v", out.Errors)
	}
	if data["pages"] != 2 || data["format"] != "png" || data["device"] != "test" || data["outputs"].([]fields)[1]["page"] != 2 {
		t.Errorf("%v", data)
	}
}

// The path of the program comes before a message of getopt.
func TestProgramPath(t *testing.T) {
	tool(t, `if [ "$mode" = check ]; then echo "$0: option '--mode' requires an argument" >&2; exit 1; fi`)
	v, _ := run(t, newCall(t, "check", nil, []string{"mode=Gray"}))
	if v != (contract.Verdict{Lead: client.CodeOptionInvalid, Exit: contract.ExitUsage}) {
		t.Errorf("%+v", v)
	}
}
