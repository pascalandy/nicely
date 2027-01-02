package ffsubsync

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func expect(t *testing.T, c provider.Call, want contract.Verdict) contract.Outcome {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	out := handle(t.Context(), c)
	if got := m.Registry().Decide(out); got != want {
		t.Fatalf("%s: got %+v, want %+v: %v", c.Path, got, want, out.Errors)
	}
	return out
}

func TestPreparation(t *testing.T) {
	d := t.TempDir()
	c := shift(t, d)
	in, out := c.Args[0], c.Args[1]
	alias := d + "/alias.srt"
	if err := os.Link(in, alias); err != nil {
		t.Fatal(err)
	}
	bad := contract.Verdict{Lead: "FFSUBSYNC_INVALID_INPUT", Exit: 2}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	for _, path := range []string{in, alias} {
		c.Args = []string{in, path}
		providertest.Refuses(t, Provider, c, usage, d)
	}
	c.Args = []string{in, out}
	for _, v := range []string{"0", "0.0001", "-0.0001"} {
		c.Flags["seconds"] = v
		providertest.Refuses(t, Provider, c, usage, d)
	}
	c.Flags["seconds"] = "-2"
	put(t, in, []byte(cue+"\n\n"+shifted))
	providertest.Refuses(t, Provider, c, bad, d)
	c.Flags["seconds"] = "1"
	put(t, in, []byte(strings.TrimSuffix(cue, "Café")+"\n\n"+shifted))
	providertest.Refuses(t, Provider, c, bad, d)
	put(t, in, []byte(cue))
	c.Path = "ffsubsync sync"
	c.Args = []string{put(t, d+"/bad.npz", decode(t, speech)[:100]), in, out}
	providertest.Refuses(t, Provider, c, bad, d)
	c.Path = "ffsubsync merge"
	c.Args[0] = put(t, d+"/film.wav", []byte("RIFFsynthetic audio"))
	providertest.Refuses(t, Provider, c, bad, d)
	c.Path = "ffsubsync auto-detect"
	c.Args = []string{c.Args[0], out}
	providertest.Refuses(t, Provider, c, bad, d)
	put(t, d+"/film.en.srt", []byte(cue))
	put(t, d+"/film.fr.srt", []byte(cue))
	providertest.Refuses(t, Provider, c, bad, d)
}

const copyInput = `[ -z "$FFREPORT" ] || exit 9
/bin/cp "$3" "${1%/*}/aligned.srt"
`

func TestReferences(t *testing.T) {
	fake(t, copyInput)
	t.Setenv("FFREPORT", "file=leak.log")
	d := t.TempDir()
	c := shift(t, d)
	in := c.Args[0]
	npz := put(t, d+"/speech.NPZ", decode(t, speech))
	audio := put(t, d+"/film.wav", []byte("RIFFsynthetic audio"))
	put(t, d+"/film.en.srt", []byte(cue))
	c.Path = "ffsubsync sync"
	c.Args = []string{npz, in, d + "/sync.srt"}
	expect(t, c, contract.Verdict{})
	c.Path = "ffsubsync overwrite"
	c.Args = []string{npz, in}
	c.Flags["force"] = "true"
	expect(t, c, contract.Verdict{})
	c.Path = "ffsubsync auto-detect"
	c.Args = []string{audio, d + "/auto.srt"}
	c.Flags["dry-run"] = "true"
	plan := expect(t, c, contract.Verdict{})
	checks := plan.Data.(map[string]any)["pending_checks"].([]provider.PendingCheck)
	if len(checks) != 2 || checks[1].ID != "media.decode" {
		t.Fatal(checks)
	}
	delete(c.Flags, "dry-run")

	expect(t, c, contract.Verdict{})
}

func TestFailedWork(t *testing.T) {
	d := t.TempDir()
	c := shift(t, d)
	in, out := c.Args[0], c.Args[1]
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: 1}
	fake(t, "exit 37")
	expect(t, c, runtime)
	fake(t, copyInput)
	c.Path = "ffsubsync sync"
	c.Args = []string{put(t, d+"/cut.wav", []byte("RIFFsynthetic audio")), in, out}
	put(t, os.Getenv("PATH")+"/ffmpeg", []byte(`#!/bin/sh
if [ "$1" = -version ]; then echo 'ffmpeg version n9.1'; exit 0; fi
echo progress=end
echo '[error] premature end' >&2
exit 0
`))
	expect(t, c, runtime)
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("published truncated input")
	}
	c.Path = "ffsubsync overwrite"
	c.Args = []string{put(t, d+"/ref.srt", []byte(cue)), in}
	c.Flags["force"] = "true"
	original := cue + "\n\n" + shifted
	put(t, in, []byte(original))
	fake(t, `/bin/cp "$1" "${1%/*}/aligned.srt"`)
	expect(t, c, runtime)
	if b, err := os.ReadFile(in); err != nil || string(b) != original {
		t.Fatal("lost original")
	}
}

func TestPublication(t *testing.T) {
	d := t.TempDir()
	t.Chdir(d)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "ln"); err != nil {
		t.Fatal(err)
	}
	c := shift(t, d)
	c.Args = []string{put(t, "-in.srt", []byte(cue)), "ln/../via.srt"}
	result := put(t, d+"/expected", []byte(shifted))
	script := `/bin/cp "` + result + `" "${2%/*}/aligned.srt"`
	fake(t, script)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	expect(t, c, contract.Verdict{})
	if info, err := os.Stat("real/via.srt"); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
	c.Args[1] = "race.srt"
	fake(t, "echo other > race.srt\n"+script)
	expect(t, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2})
	if b, err := os.ReadFile("race.srt"); err != nil || string(b) != "other\n" {
		t.Fatal("overwrote competing file")
	}
}

func TestLongCaptions(t *testing.T) {
	d := t.TempDir()
	c := shift(t, d)
	put(t, c.Args[0], []byte("1\n00:00:01,000 --> 00:00:16,000\na\n\nb\n\n\n2\n00:00:20,000 --> 00:00:21,000\nc"))
	want := "1\n00:00:02,000 --> 00:00:17,000\na\nb\n\n2\n00:00:21,000 --> 00:00:22,000\nc"
	for _, bad := range []string{strings.Replace(want, "17,", "12,", 1), strings.Replace(want, "a\n", "extra\n", 1), strings.Replace(want, "21,", "20,", 1)} {
		fake(t, `/bin/cp "`+put(t, d+"/wrong", []byte(bad))+`" "${2%/*}/aligned.srt"`)
		expect(t, c, contract.Verdict{Lead: contract.Runtime, Exit: 1})
	}
	fake(t, `case "$*" in *"--max-subtitle-seconds 3600000000"*) ;; *) exit 1;; esac
/bin/cp "`+put(t, d+"/good", []byte(want))+`" "${2%/*}/aligned.srt"`)
	expect(t, c, contract.Verdict{})
}

func TestDroppedCue(t *testing.T) {
	for _, kind := range []string{"sync", "auto-detect", "overwrite", "merge", "offset", "test-case"} {
		t.Run(kind, func(t *testing.T) {
			data := []byte(cue)
			switch kind {
			case "merge":
				data = []byte(cue + "\nCafé")
			case "offset":
				data = []byte(shifted)
			case "test-case":
				data = decode(t, archive)
			}
			c := damaged(kind)(t, data).Call
			input := c.Args[1]
			switch kind {
			case "offset":
				input = c.Args[0]
			case "auto-detect":
				input = strings.TrimSuffix(c.Args[0], ".mkv") + ".srt"
			}
			before, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			original := string(before) + "\n\n2\n00:00:05,000 --> 00:00:06,000\nMissing"
			put(t, input, []byte(original))
			expect(t, c, contract.Verdict{Lead: contract.Runtime, Exit: 1})
			if b, err := os.ReadFile(input); err != nil || string(b) != original {
				t.Fatal("source changed")
			}
			if kind != "overwrite" {
				if _, err := os.Stat(c.Args[len(c.Args)-1]); !os.IsNotExist(err) {
					t.Fatal("published incomplete result")
				}
			}
		})
	}
}

func TestUnsupportedAudioHint(t *testing.T) {
	c := damaged("auto-detect")(t, []byte(cue)).Call
	put(t, os.Getenv("PATH")+"/ffmpeg", []byte(`#!/bin/sh
if [ "$1" = -version ]; then echo 'ffmpeg version n9.1'; exit 0; fi
echo '[aist#0:0/none @ 0xabc] [error] Decoding requested, but no decoder found for: none' >&2
exit 234
`))
	result := expect(t, c, contract.Verdict{Lead: contract.Runtime, Exit: 1})
	hint := result.Errors[0].Hint
	for _, step := range []string{"audio", "ffsubsync extract", "ffsubsync sync", "SRT"} {
		if !strings.Contains(hint, step) {
			t.Fatalf("missing %q in %q", step, hint)
		}
	}
}

func TestEmptySubtitleInput(t *testing.T) {
	for _, operation := range []string{"offset", "sync", "merge", "test-case"} {
		t.Run(operation, func(t *testing.T) {
			d := t.TempDir()
			c := shift(t, d)
			if operation == "offset" {
				c.Args[0] = ""
			} else {
				c.Path = "ffsubsync " + operation
				c.Flags = map[string]string{}
				c.Args = []string{c.Args[0], "", c.Args[1]}
				if operation == "test-case" {
					c.Args[2] = d + "/case.tar.gz"
				}
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "FFSUBSYNC_INVALID_INPUT", Exit: 2}, d)
		})
	}
}
