package rsgain

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const header = `Filename\tLoudness (LUFS)\tGain (dB)\tPeak\t Peak (dB)\tPeak Type\tClipping Adjustment?\n`

// answer is a fake rsgain that knows the MP3 fixtures. It gives each file one row, and each copy the
// tags that rsgain 3.8 wrote.
const answer = `mode=$3; tags=tagged.mp3
case " $* " in *" -a "*) tags=album.mp3;; esac
printf '` + header + `'
for a in "$@"; do case $a in *.mp3)
  [ $mode = i ] && cp "$FIXTURES/$tags" "$a"
  [ $mode = d ] && cp "$FIXTURES/song.mp3" "$a"
  printf '%s\t-34.13\t16.13\t0.030457\t-30.33\tSample\tN\n' "${a##*/}";; esac; done
[ $tags = tagged.mp3 ] || printf 'Album\t-34.13\t16.13\t0.030457\t-30.33\tSample\tN\n'
`

type flags = map[string]string

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fixtures writes the files of the live plan in a new folder.
func fixtures(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var live struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(raw, &live); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, b := range live.Fixtures {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// fake installs a shell script as rsgain, whose body runs for each call but the version probe.
func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'rsgain 3.8 - using:'; exit 0; }\n" + body
	if err := os.WriteFile(filepath.Join(bin, "rsgain"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("FIXTURES", fixtures(t))
}

// call builds a call on the files of dir.
func call(t *testing.T, dir, path string, f flags, names ...string) provider.Call {
	t.Helper()
	args := make([]string, len(names))
	for i, name := range names {
		args[i] = dir + "/" + name
	}
	if out, ok := f["output"]; ok && out != "" {
		f["output"] = dir + "/" + out
	}
	return provider.Call{Path: path, Args: args, Flags: f, Printer: printer(t), JSON: true}
}

func run(t *testing.T, c provider.Call) contract.Outcome {
	t.Helper()
	return Provider.Handlers[c.Path](t.Context(), c)
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestHumanOutput(t *testing.T) {
	fake(t, answer)
	dir := fixtures(t)
	for path, want := range map[string]string{
		"rsgain scan":       `song.mp3": loudness -34.13 LUFS, gain 16.13 dB, peak 0.030457`,
		"rsgain tag":        "Tags written: ",
		"rsgain untag":      "Loudness tags removed: 2.",
		"rsgain album scan": "Album: loudness -34.13 LUFS",
		"rsgain album tag":  "Album: loudness -34.13 LUFS",
	} {
		var stdout bytes.Buffer
		file := "song.mp3"
		if path == "rsgain untag" {
			file = "tagged.mp3"
		}
		c := call(t, dir, path, flags{"force": "true"}, file)
		c.JSON, c.Stdout = false, &stdout
		if out := run(t, c); len(out.Errors) != 0 || !strings.Contains(stdout.String(), want) {
			t.Fatalf("%s: %+v, printed %q", path, out, stdout.String())
		}
	}
}
