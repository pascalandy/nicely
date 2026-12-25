package libheif

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/libheif/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
	output := filepath.Join(dir, "x.png")
	api := client.Client{Manifest: manifest}
	tool(t, "")
	writeFile(t, output, "old")
	r := request(t.Context(), newCall(t, "convert", nil, input, output))
	r.Confirm = func(path string) error {
		writeFile(t, path+".new", "other")
		if err := os.Remove(path); err != nil {
			return err
		}
		return os.Mkdir(path, 0o700)
	}
	call := newCall(t, "convert", nil, input, output)
	_, err := api.Write(t.Context(), call, r)
	if v := registry(t).Decide(failure(call, err)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("a folder in place of the old file: %+v", v)
	}
	// A file appears after its check, before anything is saved.
	tool(t, two)
	dir = t.TempDir()
	writeFile(t, dir+"/x-2.png", "old")
	r.Output = dir + "/x.png"
	r.Confirm = func(path string) error { return os.Link(input, dir+"/x-1.png") }
	_, err = api.Write(t.Context(), call, r)
	if v := registry(t).Decide(failure(call, err)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("a new file in the way: %+v", v)
	}
	if raw, _ := os.ReadFile(dir + "/x-2.png"); string(raw) != "old" || names(t, dir) != "x-1.png x-2.png" {
		t.Errorf("the other writer lost its file: %q %s", raw, names(t, dir))
	}
}

// TestConflict lets another program take the second name after the check, so the first file is already saved.
func TestConflict(t *testing.T) {
	tool(t, `put "image-3.$ext" 'Written to'; `+two)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
	last := writeFile(t, dir+"/x-1.png", "old")
	call := newCall(t, "convert", nil, input, dir+"/x.png")
	r := request(t.Context(), call)
	r.Confirm = func(string) error { return os.Link(input, dir+"/x-3.png") }
	_, err := client.Client{Manifest: manifest}.Write(t.Context(), call, r)
	if v := registry(t).Decide(failure(call, err)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("a file in the way before any other is saved: %+v", v)
	}
	if err := os.Remove(dir + "/x-3.png"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(last, dir+"/x-2.png"); err != nil {
		t.Fatal(err)
	}
	r.Confirm = func(string) error { return os.Link(input, dir+"/x-1.png") }
	_, err = client.Client{Manifest: manifest}.Write(t.Context(), call, r)
	if v := registry(t).Decide(failure(call, err)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("a file in the way after another is saved: %+v", v)
	}
	if raw, _ := os.ReadFile(dir + "/x-1.png"); string(raw) != "x" || names(t, dir) != "x-1.png x-2.png x-3.png" {
		t.Errorf("the other writer lost its file: %q %s", raw, names(t, dir))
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
		output := writeFile(t, filepath.Join(dir, "x.png"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "convert", flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.heic"), "x"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}

// TestForcedConflict lets another program write a numbered output during the decoding, although the caller passed --force.
func TestForcedConflict(t *testing.T) {
	input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
	for _, old := range []string{"", "old"} {
		dir := t.TempDir()
		writeFile(t, dir+"/x-1.png", "first")
		if old != "" {
			writeFile(t, dir+"/x-2.png", old)
		}
		tool(t, `echo other > '`+dir+`/new'; /bin/mv '`+dir+`/new' '`+dir+`/x-2.png'; `+two)
		if v, _ := run(t, newCall(t, "convert", flags{"force": "true"}, input, dir+"/x.png")); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Errorf("%q: %+v", old, v)
		}
		first, _ := os.ReadFile(dir + "/x-1.png")
		second, _ := os.ReadFile(dir + "/x-2.png")
		if string(first) != "first" || string(second) != "other\n" || names(t, dir) != "x-1.png x-2.png" {
			t.Errorf("%q: a file is lost: %q %q %s", old, first, second, names(t, dir))
		}
	}
}
