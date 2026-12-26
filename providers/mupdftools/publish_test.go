package mupdftools

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// pngTool is a mutool that writes a valid image after the shell commands of first.
func pngTool(t *testing.T, first string) {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	fixture := write(t, t.TempDir(), "page.png", data.String())
	fakeTool(t, probeOK, first+"\n/bin/cat '"+fixture+"' > \"$out\"")
}

func TestPublishesOneFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	log := filepath.Join(t.TempDir(), "args")
	pngTool(t, `echo "$@" > '`+log+`'`)
	write(t, dir, "-1-2.pdf", "%PDF-1.7")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	got := run(t, "mupdftools render-page", []string{"-1-2.pdf", "out.png"}, map[string]string{"page": "2"})
	if len(got.Errors) != 0 {
		t.Fatalf("errors = %+v", got.Errors)
	}
	info, err := os.Stat("out.png")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("output = %v, %v", info, err)
	}
	args, err := os.ReadFile(log)
	if err != nil || !strings.HasSuffix(string(args), "-r 150 ./-1-2.pdf 2\n") {
		t.Fatalf("arguments = %q, %v", args, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("the folder holds %v", entries)
	}
}

// TestRepair reads a damaged PDF. The answer tells it in both modes, and a script never runs in a dry run.
func TestRepair(t *testing.T) {
	dir := t.TempDir()
	doc := write(t, dir, "doc.pdf", "%PDF-1.7")
	for _, dry := range []string{"true", "false"} {
		fakeTool(t, probeCut, "")
		got := run(t, "mupdftools clean", []string{doc, filepath.Join(dir, "out.pdf")}, map[string]string{"dry-run": dry})
		if len(got.Errors) != 1 || got.Errors[0].Code != client.CodeOutputInvalid {
			t.Fatalf("a result that still needs a repair = %+v", got)
		}
	}
	marker := filepath.Join(dir, "ran")
	fakeTool(t, probeOK, ": > '"+marker+"'")
	got := run(t, "mupdftools run-script", []string{doc, filepath.Join(dir, "out.txt")}, map[string]string{"dry-run": "true"})
	if _, err := os.Stat(marker); len(got.Errors) != 0 || err == nil {
		t.Fatalf("the dry run of a script = %+v, %v", got, err)
	}
}

func TestCompetingWriters(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags map[string]string
		want  contract.Verdict
	}{
		{"create", nil, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		{"replace", map[string]string{"force": "true"}, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			write(t, dir, "doc.pdf", "%PDF-1.7")
			pngTool(t, "echo other > '"+dir+"/out.png'")
			got := registry(t).Decide(run(t, "mupdftools render-page", []string{"doc.pdf", "out.png"}, tc.flags))
			if got != tc.want {
				t.Fatalf("verdict = %+v, want %+v", got, tc.want)
			}
			if data, _ := os.ReadFile("out.png"); string(data) != "other\n" {
				t.Fatalf("the other file now holds %q", data)
			}
		})
	}
}

func TestDryRunAndText(t *testing.T) {
	dir := t.TempDir()
	doc := write(t, dir, "doc.pdf", "%PDF-1.7")
	pngTool(t, "")
	var text bytes.Buffer
	call := provider.Call{Path: "mupdftools render-page", Args: []string{doc, filepath.Join(dir, "out.png")}, Flags: map[string]string{"dry-run": "true"}, Stdout: &text, Printer: testPrinter(t)}
	got := Provider.Handlers[call.Path](t.Context(), call)
	if len(got.Errors) != 0 || !strings.HasPrefix(text.String(), "Planned ") {
		t.Fatalf("dry run = %+v, %q", got, text.String())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("the dry run left %v", entries)
	}
	text.Reset()
	fakeTool(t, probeOK, `printf 'a\033[2Jb\n'`)
	call = provider.Call{Path: "mupdftools show-object", Args: []string{doc, "1"}, Stdout: &text, Printer: testPrinter(t)}
	if got := Provider.Handlers[call.Path](t.Context(), call); len(got.Errors) != 0 || text.String() != "a.[2Jb\n" {
		t.Fatalf("text = %q, %+v", text.String(), got.Errors)
	}
}

func TestCancels(t *testing.T) {
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.signal.String(), func(t *testing.T) {
			dir := t.TempDir()
			doc, marker := write(t, dir, "doc.pdf", "%PDF-1.7"), filepath.Join(t.TempDir(), "started")
			fakeTool(t, probeOK, ": > '"+marker+"'\nexec /bin/sleep 10")
			call := provider.Call{Path: "mupdftools clean", Args: []string{doc, filepath.Join(dir, "out.pdf")}, JSON: true, Printer: testPrinter(t)}
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		})
	}
}
