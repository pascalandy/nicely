package mpv

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"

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

func TestFrameDirectory(t *testing.T) {
	for _, kind := range []string{"new", "trailing slash", "linked parent", "write only", "readonly parent", "retarget", "existing link", "dangling link"} {
		t.Run(kind, func(t *testing.T) {
			d := t.TempDir()
			for _, name := range []string{"a", "b"} {
				if err := os.Mkdir(d+"/"+name, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink("a", d+"/current"); err != nil {
				t.Fatal(err)
			}
			out := d + "/current/frames"
			if kind == "linked parent" {
				if err := os.Mkdir(d+"/a/sub", 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("a/sub", d+"/link"); err != nil {
					t.Fatal(err)
				}
				out = d + "/link/../frames"
			}
			if kind == "write only" {
				if err := os.Mkdir(out, 0o300); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(out, 0o700); err != nil {
						t.Error(err)
					}
				})
			}
			if kind == "trailing slash" {
				out += "/"
			}
			action := ":"
			if kind == "retarget" {
				action = `/bin/rm "` + d + `/current" && /bin/ln -s b "` + d + `/current"`
			}
			if kind == "existing link" || kind == "dangling link" {
				if err := os.Mkdir(out, 0o700); err != nil {
					t.Fatal(err)
				}
				if kind == "existing link" {
					if err := os.WriteFile(out+"/original", []byte("keep"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink("original", out+"/00000001.png"); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "readonly parent" {
				if err := os.Mkdir(out, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(d+"/a", 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(d+"/a", 0o700); err != nil {
						t.Error(err)
					}
				})
			}
			input := writerTool(t, action)
			c := newCall(t, "frame extract", input, out)
			c.Flags["force"] = "true"
			c.Flags["dry-run"] = "true"
			assertVerdict(t, runCall(t, c), "", 0)
			ctx, err := platform.PrepareOutputs(t.Context(), nil, out)
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.NewDirect().ExtractFrames(ctx, client.FrameExtractReq{Input: input, OutputDir: out, Force: true})
			if kind == "retarget" {
				if !errors.Is(err, platform.ErrOutputChanged) {
					t.Fatalf("retarget: %v", err)
				}
				for _, dir := range []string{"a", "b"} {
					if _, e := os.Stat(d + "/" + dir + "/frames"); !os.IsNotExist(e) {
						t.Fatalf("published in %s", dir)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Files) != 1 || result.Files[0] != strings.TrimRight(out, "/")+"/00000001.png" {
				t.Errorf("returned frame names: %v", result.Files)
			}
			if b, e := os.ReadFile(out + "/00000001.png"); e != nil || string(b) != "png\n" {
				t.Fatalf("frame: %q %v", b, e)
			}
			b, e := os.ReadFile(out + "/original")
			if kind == "existing link" {
				if e != nil || string(b) != "keep" {
					t.Fatalf("target: %q %v", b, e)
				}
			} else if !os.IsNotExist(e) {
				t.Fatalf("unexpected target: %v", e)
			}
		})
	}
}

func TestFrameCannotReplaceInput(t *testing.T) {
	input := writerTool(t, ":")
	dir := t.TempDir()
	if err := os.Link(input, dir+"/00000001.png"); err != nil {
		t.Fatal(err)
	}
	c := newCall(t, "frame extract", input, dir)
	c.Flags["frames"] = "1"
	c.Flags["force"] = "true"
	c.Flags["dry-run"] = "true"
	assertVerdict(t, runCall(t, c), "", 0)
	if _, err := client.NewDirect().ExtractFrames(t.Context(), client.FrameExtractReq{Input: input, OutputDir: dir, Force: true}); err == nil {
		t.Fatal("replaced input alias")
	}
}

func TestFrameOutsideRequestedCount(t *testing.T) {
	input := writerTool(t, ":")
	dir := t.TempDir()
	if err := os.Symlink(input, dir+"/00000010.png"); err != nil {
		t.Fatal(err)
	}
	for _, count := range []string{"1", "10", ""} {
		c := newCall(t, "frame extract", input, dir)

		c.Flags["dry-run"] = "true"
		if count != "" {
			c.Flags["frames"] = count
		}
		o := runCall(t, c)
		assertVerdict(t, o, "", 0)
		if o.Data.(fields)["confirmation_required"] == true {
			t.Fatal("input prompted for replacement")
		}
	}
}

func TestFramePaddingConsent(t *testing.T) {
	input := writerTool(t, ":")
	for _, tc := range []struct {
		name      string
		collision bool
	}{{"0000001.png", false}, {"00000001.png", true}, {"000000001.png", false}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(dir+"/"+tc.name, []byte("other"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := newCall(t, "frame extract", input, dir)
			c.Flags["frames"] = "1"
			c.Flags["dry-run"] = "true"
			o := runCall(t, c)
			assertVerdict(t, o, "", 0)
			if o.Data.(fields)["confirmation_required"] != tc.collision {
				t.Fatal("an unrelated frame prompted for replacement")
			}
		})
	}
}
