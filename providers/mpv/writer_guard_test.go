package mpv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/mpv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func writerTool(t *testing.T, action string) string {
	t.Helper()
	input := setupStubMPV(t).input
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = --version ]; then echo 'mpv v0.42.0'; exit 0; fi
` + action + `
for arg; do
 case "$arg" in
 --ao-pcm-file=*) echo audio > "${arg#--ao-pcm-file=}"; echo '[ao/pcm] PCM: Samplerate: 44100 Hz Channels: 2 Format: s16';;
 --o=*) echo encoded > "${arg#--o=}"; echo '[encode] video: encoded 100 bytes'; echo '[encode] muxing overhead 10 bytes';;
 --vo-image-outdir=*) echo png > "${arg#--vo-image-outdir=}/00000001.png"; echo 'Exiting... (End of file)';;
 esac
done
`
	if err := os.WriteFile(bin+"/mpv", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return input
}

func TestWriterGuard(t *testing.T) {
	codes := providertest.WriterCodes{Create: contract.ConfirmationRequired, Force: client.CodeOutputFailed}
	providertest.CompetingWriter(t, Provider, "mpv audio extract", "out.wav", func(t *testing.T, output, action string) provider.Call {
		return newCall(t, "audio extract", writerTool(t, action), output)
	}, codes)
	providertest.CompetingWriter(t, Provider, "mpv encode", "out.mkv", func(t *testing.T, output, action string) provider.Call {
		return newCall(t, "encode", writerTool(t, action), output)
	}, codes)
	providertest.CompetingWriter(t, Provider, "mpv frame extract", "00000001.png", func(t *testing.T, output, action string) provider.Call {
		dir, _ := filepath.Split(output)
		return newCall(t, "frame extract", writerTool(t, action), dir)
	}, codes)
}

func TestFrameHardLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/00000001.png", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(dir+"/00000001.png", dir+"/00000002.png"); err != nil {
		t.Fatal(err)
	}
	input := writerTool(t, `for arg; do case "$arg" in --vo-image-outdir=*) echo second > "${arg#--vo-image-outdir=}/00000002.png";; esac; done`)
	if _, err := client.NewDirect().ExtractFrames(t.Context(), client.FrameExtractReq{Input: input, OutputDir: dir, Force: true}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"00000001.png": "png\n", "00000002.png": "second\n"} {
		if got, err := os.ReadFile(dir + "/" + name); err != nil || string(got) != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}
