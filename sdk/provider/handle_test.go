package provider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
)

// A person always sees what a command did. handle adds the default line
// only when a command of another kind than text succeeds, without --json,
// and nothing reached its stdout.
func TestHandlePrintsTheDefaultLineOnlyForASilentSuccess(t *testing.T) {
	catalogs, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	silent := func(context.Context, Call) contract.Outcome {
		return contract.Outcome{Data: map[string]string{"path": "out.pdf"}}
	}
	for name, c := range map[string]struct {
		handler Handler
		kind    contract.ResultKind
		flags   map[string]string
		json    bool
		stdout  string
		exit    int
	}{
		"success": {handler: silent, kind: contract.ResultObject, stdout: "Done.\n"},
		"dry run": {handler: silent, kind: contract.ResultObject, flags: map[string]string{"dry-run": "true"}, stdout: "Dry run: nothing was changed.\n"},
		"report":  {handler: silent, kind: contract.ResultReport, stdout: "Done.\n"},
		"json":    {handler: silent, kind: contract.ResultObject, json: true, stdout: `{"ok":true,"contract_version":1,"path":"out.pdf"}` + "\n"},
		"text":    {handler: silent, kind: contract.ResultText},
		"own text": {kind: contract.ResultObject, stdout: "Wrote out.pdf.\n", handler: func(_ context.Context, call Call) contract.Outcome {
			_, _ = fmt.Fprintln(call.Stdout, "Wrote out.pdf.")
			return contract.Outcome{}
		}},
		// The runner hands the file of Stdout to a program, which writes
		// to it without Write. The program may print nothing at all.
		"program": {kind: contract.ResultObject, handler: func(_ context.Context, call Call) contract.Outcome {
			_ = call.Stdout.(interface{ File() *os.File }).File()
			return contract.Outcome{}
		}},
		"warning": {kind: contract.ResultObject, stdout: "Done.\n", handler: func(context.Context, Call) contract.Outcome {
			return contract.Outcome{Warnings: []contract.Problem{{Code: "PROBE_NOTE", Message: "m", Hint: "h"}}}
		}},
		"failure": {kind: contract.ResultObject, exit: int(contract.ExitRuntime), handler: func(context.Context, Call) contract.Outcome {
			return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: "m", Hint: "h"}}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			stdout, err := os.Create(filepath.Join(dir, "stdout"))
			if err != nil {
				t.Fatal(err)
			}
			stderr, err := os.Create(filepath.Join(dir, "stderr"))
			if err != nil {
				t.Fatal(err)
			}
			l := loaded{Provider: Provider{Handlers: map[string]Handler{"probe run": c.handler}}, manifest: contract.Manifest{Domain: "probe"}, catalogs: catalogs}
			s := selection{command: contract.Command{Path: []string{"probe", "run"}, Result: contract.Result{Kind: c.kind}}, call: Call{Path: "probe run", Flags: c.flags}}
			g := command.Globals{JSON: c.json, NoInput: true, NoColor: true}
			exit := l.handle(s, catalogs.Printer("en"), g, l.manifest.Registry(), command.NewOutput(stdout), stdout, stderr)
			if exit != c.exit {
				t.Errorf("exit = %d, want %d", exit, c.exit)
			}
			got, err := os.ReadFile(stdout.Name())
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.stdout {
				t.Errorf("stdout = %q, want %q", got, c.stdout)
			}
		})
	}
}
