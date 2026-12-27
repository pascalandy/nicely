package autoeditor

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
	"github.com/pascalandy/nicely/sdk/platform"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	codes := providertest.WriterCodes{Create: contract.Runtime, Force: contract.Runtime}
	providertest.CompetingWriter(t, Provider, "autoeditor edit", "out.mp4", func(t *testing.T, output, action string) provider.Call {
		input := t.TempDir() + "/in.mp4"
		writeSample(t, input)
		stubPrograms(t, `#!/bin/sh
if [ "$1" = --version ]; then echo 31.12.0; exit 0; fi
`+action+`for out; do :; done; echo video > "$out"`, "")
		c := testCall(t, "edit", input)
		c.Flags["output"] = output
		return c
	}, codes)
	providertest.CompetingWriter(t, Provider, "autoeditor clip-sequence", "out-0.mp4", func(t *testing.T, output, action string) provider.Call {
		input := t.TempDir() + "/in.mp4"
		writeSample(t, input)
		stubPrograms(t, `#!/bin/sh
if [ "$1" = --version ]; then echo 31.12.0; exit 0; fi
`+action+`for out; do :; done; echo video > "${out%.mp4}-0.mp4"`, "")
		c := testCall(t, "clip-sequence", input)
		c.Flags["output"] = strings.TrimSuffix(output, "-0.mp4") + ".mp4"
		return c
	}, codes)
}

func TestClipConflictPreservesSet(t *testing.T) {
	for _, last := range []string{"0", "1"} {
		t.Run("last-"+last, func(t *testing.T) {
			d := t.TempDir()
			for _, name := range []string{"in.mp4", "out-0.mp4", "out-1.mp4"} {
				if err := os.WriteFile(d+"/"+name, []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			stubPrograms(t, `#!/bin/sh
if [ "$1" = --version ]; then echo 31.12.0; exit 0; fi
for out; do :; done
echo video > "${out%.mp4}-0.mp4"
echo video > "${out%.mp4}-`+last+`.mp4"
echo conflict > "`+d+`/out-1.mp4"
`, "")
			_, err := client.NewDirect().ClipSequence(t.Context(), d+"/in.mp4", d+"/out.mp4", client.EditOpts{}, client.RenderOpts{}, 0)
			if !errors.Is(err, platform.ErrOutputChanged) {
				t.Fatalf("conflict: %v", err)
			}
			if got, err := os.ReadFile(d + "/out-0.mp4"); err != nil || string(got) != "original" {
				t.Fatalf("first clip changed %q %v", got, err)
			}
		})
	}
}

func TestStaleClipLink(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"in.mp4", "out-0.mp4", "previous.mp4"} {
		if err := os.WriteFile(d+"/"+name, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("previous.mp4", d+"/out-1.mp4"); err != nil {
		t.Fatal(err)
	}
	stubPrograms(t, `#!/bin/sh
if [ "$1" = --version ]; then echo 31.12.0; exit 0; fi
for out; do :; done
echo video > "${out%.mp4}-0.mp4"
`, "")
	c := testCall(t, "clip-sequence", d+"/in.mp4")
	c.Flags["output"] = d + "/out.mp4"
	c.Flags["force"] = "true"
	out := Provider.Handlers[c.Path](t.Context(), c)
	if len(out.Errors) != 0 {
		t.Fatal(out.Errors)
	}
	if _, err := os.Lstat(d + "/out-1.mp4"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale clip: %v", err)
	}
	if b, err := os.ReadFile(d + "/previous.mp4"); err != nil || string(b) != "original" {
		t.Fatalf("link target: %q %v", b, err)
	}
}
