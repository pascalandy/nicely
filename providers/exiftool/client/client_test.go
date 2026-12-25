package client_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/exiftool"
	"github.com/pascalandy/nicely/providers/exiftool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func fake(t *testing.T, script string) client.Client {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "exiftool"), []byte("#!/bin/sh\n[ \"$1\" = -ver ] && { echo 13.68; exit 0; }\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return client.Client{Manifest: exiftool.Provider.Manifest}
}

func photo(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCancellation(t *testing.T) {
	input := photo(t)
	marker := filepath.Join(t.TempDir(), "started")
	c := fake(t, ": > '"+marker+"'\nexec /bin/sleep 10\n")
	m, err := contract.ParseManifest(exiftool.Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{input}}, func(ctx context.Context) contract.Outcome {
			_, err := c.Export(ctx, provider.Call{Path: "exiftool export", JSON: true}, "json", client.Query{Inputs: []string{input}}, client.Target{Output: input + ".json"})
			var wrapped *client.WrapOutcomeError
			if errors.As(err, &wrapped) {
				return wrapped.Outcome
			}
			return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: "unexpected"}}}
		})
		if _, err := os.Lstat(input + ".json"); err == nil {
			t.Fatal("published a partial report")
		}
	}
}

// TestReadArguments proves the words of a call: no configuration, the flags, then the paths.
func TestReadArguments(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := fake(t, `for word in "$@"; do echo "<$word>" >> '`+log+`'; done; echo '[]'`)
	t.Chdir(filepath.Dir(photo(t)))
	if err := os.Rename("photo.jpg", "-photo.jpg"); err != nil {
		t.Fatal(err)
	}
	_, err := c.Read(t.Context(), provider.Call{Path: "exiftool read"}, client.Query{
		Inputs: []string{"-photo.jpg"}, Tags: []string{"csv", "EXIF:All"}, DateFormat: "%Y", Numeric: true, Embedded: true, Recurse: true, Extensions: []string{"jpg"},
	})
	data, _ := os.ReadFile(log)
	want := "<-config> <> <-j> <-G1> <-n> <-ee> <-d> <%Y> <-r> <-ext> <jpg> <-All:csv> <-EXIF:All> <--> <./-photo.jpg>"
	if got := strings.Join(strings.Fields(string(data)), " "); err != nil || got != want {
		t.Fatalf("got %s %v", got, err)
	}
}

func TestPhysicalParent(t *testing.T) {
	c := fake(t, `echo '[{"SourceFile":"x"}]'`)
	input := photo(t)
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(filepath.Dir(input), "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(filepath.Dir(input), "sub"), filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(t.Context(), provider.Call{Path: "exiftool read"}, client.Query{Inputs: []string{base + "/link/../photo.jpg"}}); err != nil {
		t.Fatal(err)
	}
}
