package pdftk

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/pdftk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestMissingProgram(t *testing.T) {
	dir := folderOf(t)
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, tc := range writers {
		providertest.Refuses(t, Provider, newCall(t, tc.verb, tc.flags, strings.Fields(tc.args)...), want, dir)
	}
	for _, verb := range []string{"burst", "unpack"} {
		providertest.Refuses(t, Provider, newCall(t, verb, nil, "full.pdf", "folder"), want, dir)
	}
	for _, verb := range []string{"info", "fields", "annotations"} {
		if v, _ := run(t, newCall(t, verb, nil, "a.pdf")); v != want {
			t.Errorf("%s: %+v", verb, v)
		}
	}
}

// TestCompetingWriter lets another program take an output while pdftk works.
func TestCompetingWriter(t *testing.T) {
	folderOf(t)
	dir := t.TempDir()
	path := dir + "/x"
	take := `[ -z "$out" ] || { echo other >'` + dir + `/new'; /bin/mv '` + dir + `/new' '` + path + `'; }`
	tool(t, take)
	if v, _ := run(t, newCall(t, "rewrite", nil, "a.pdf", path)); v != refusal(contract.ConfirmationRequired) {
		t.Errorf("%+v", v)
	}
	want := contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}
	if v, _ := run(t, newCall(t, "rewrite", flags{"force": "true"}, "a.pdf", path)); v != want {
		t.Errorf("%+v", v)
	}
	if readFile(t, path) != "other\n" || names(t, dir) != "x" {
		t.Errorf("the other writer lost its file: %s", names(t, dir))
	}
	// A burst that meets a new file takes back nothing of the other writer, and saves no page.
	folder := t.TempDir()
	tool(t, `[ "$op" != burst ] || echo other >'`+folder+`/pg_0002.pdf'`)
	if v, _ := run(t, newCall(t, "burst", nil, "a.pdf", folder)); v != refusal(client.CodeOutputExists) {
		t.Errorf("%+v", v)
	}
	if names(t, folder) != "pg_0002.pdf" || readFile(t, folder+"/pg_0002.pdf") != "other\n" {
		t.Errorf("burst left %s", names(t, folder))
	}
}

func TestForce(t *testing.T) {
	folderOf(t)
	tool(t, "")
	if v, data := run(t, newCall(t, "rewrite", flags{"force": "true", "dry-run": "true"}, "a.pdf", "old")); v.Exit != 0 || data["overwrite"] != true || readFile(t, "old") != "old" {
		t.Errorf("%+v %v", v, data)
	}
	if v, _ := run(t, newCall(t, "rewrite", flags{"force": "true"}, "a.pdf", "old")); v.Exit != 0 || !strings.HasPrefix(readFile(t, "old"), "%PDF-1.4\n") {
		t.Errorf("%+v", v)
	}
}

// TestPasswordStaysPrivate reads the arguments that other processes can see.
func TestPasswordStaysPrivate(t *testing.T) {
	folderOf(t)
	log := filepath.Join(t.TempDir(), "log")
	tool(t, `echo "$all" >>'`+log+`'`)
	f := flags{"owner-password-file": "own.txt", "user-password-file": "usr.txt", "allow": "Printing,FillIn"}
	if v, _ := run(t, newCall(t, "encrypt", f, "a.pdf", "x")); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	calls := readFile(t, log)
	if !strings.Contains(calls, " encrypt_aes128 allow Printing FillIn owner_pw PROMPT user_pw PROMPT dont_ask\n") || strings.Contains(calls, " own") && !strings.Contains(calls, " owner_pw") || strings.Contains(calls, "usr") {
		t.Errorf("%s", calls)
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
		for verb, args := range map[string][]string{"rewrite": {"a.pdf", "old"}, "burst": {"a.pdf", "folder"}} {
			dir, marker := folderOf(t), filepath.Join(t.TempDir(), "started")
			tool(t, `[ -z "$out" ] || { : >'`+marker+`'; exec /bin/sleep 60; }`)
			f := flags{}
			if verb == "rewrite" {
				f["force"] = "true"
			}
			call := newCall(t, verb, f, args...)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		}
	}
}
