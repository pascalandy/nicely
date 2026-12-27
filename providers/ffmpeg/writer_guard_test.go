package ffmpeg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/ffmpeg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	codes := providertest.WriterCodes{Create: contract.Runtime, Force: contract.Runtime}
	providertest.CompetingWriter(t, Provider, "ffmpeg audio convert", "out.wav", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = -version ]; then echo "ffmpeg version 9.1"; exit 0; fi
` + action + `
for out; do :; done; echo audio > "$out"
`
		if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		input := t.TempDir() + "/in.mkv"
		writeSample(t, input)
		return testCall(t, "audio convert", input, output)
	}, codes)
	providertest.CompetingWriter(t, Provider, "ffmpeg attachment extract", "out.txt", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = -version ]; then echo "ffmpeg version 9.1"; exit 0; fi
` + action + `
for arg; do if [ "$next" = yes ]; then echo attachment > "$arg"; exit; fi; case "$arg" in -dump_attachment:*) next=yes;; esac; done; exit 9
`
		if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		input := t.TempDir() + "/in.mkv"
		writeSample(t, input)
		return testCall(t, "attachment extract", input, output)
	}, codes)
	providertest.CompetingWriter(t, Provider, "ffmpeg attachment extract-all", "out.txt", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		script := `#!/bin/sh
if [ "$1" = -version ]; then echo "ffmpeg version 9.1"; exit 0; fi
` + action + `
echo attachment > out.txt
`
		if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		input := t.TempDir() + "/in.mkv"
		writeSample(t, input)
		dir, _ := filepath.Split(output)
		c := testCall(t, "attachment extract-all", input, dir)
		c.Flags["force"] = "true"
		return c
	}, codes)
}

func TestAttachmentHardLinks(t *testing.T) {
	dir := t.TempDir()
	input := t.TempDir() + "/in.mkv"
	writeSample(t, input)
	writeSample(t, dir+"/a")
	if err := os.Link(dir+"/a", dir+"/b"); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = -version ]; then echo "ffmpeg version 9.1"; exit 0; fi
printf first > a
printf second > b
`
	if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if _, err := client.NewDirect().AttachmentExtractAll(t.Context(), client.AttachmentExtractAllReq{Input: input, OutputDir: dir}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a": "first", "b": "second"} {
		if got, err := os.ReadFile(dir + "/" + name); err != nil || string(got) != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}
