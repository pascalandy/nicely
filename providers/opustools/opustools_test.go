package opustools

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/opustools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, got fields, want fields) {
	t.Helper()
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s is %v, not %v", name, got[name], value)
		}
	}
}

func TestEncode(t *testing.T) {
	data := fakeTools(t, "")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	dir := t.TempDir()
	call := newCall(t, "encode", flags{"title": "Tone", "serial": "7", "save-range": dir + "/r.txt", "rate-mode": "cbr", "bitrate": "24"}, "testdata/tone.wav", dir+"/x.opus")
	v, got := run(t, call)
	want := readFile(t, "testdata/tone.opus")
	if v.Exit != 0 || readFile(t, dir+"/x.opus") != want || readFile(t, dir+"/r.txt") != readFile(t, "testdata/ranges.txt") || names(t, dir) != "r.txt x.opus" {
		t.Fatalf("%+v %v %s", v, got, names(t, dir))
	}
	check(t, got, fields{"bytes_written": int64(len(want)), "input_format": "wav", "length_checked": true, "channels": 1, "seconds": 0.1, "packets": int64(6), "packet_ms": 20.0, "serial": uint32(7), "comments": 3, "pictures": 0, "padding": 0})
	if info, err := os.Stat(dir + "/x.opus"); err != nil || info.Mode().Perm() != 0o600 {
		t.Error("wrong mode")
	}
	calls := readFile(t, data+"/calls")
	for _, part := range []string{"--quiet --bitrate=24 --hard-cbr --title=Tone --serial=7 --save-range=", " -- ./testdata/tone.wav "} {
		if !strings.Contains(calls, part) {
			t.Errorf("%q is not in %s", part, calls)
		}
	}
}

func TestDecode(t *testing.T) {
	data := fakeTools(t, "")
	dir := t.TempDir()
	for _, tc := range []struct{ name, format, result string }{{"x.wav", "", "decoded.wav"}, {"x.sound", "wav", "decoded.wav"}, {"x.pcm", "raw", "decoded.pcm"}} {
		f := flags{}
		if tc.format != "" {
			f["format"] = tc.format
		}
		v, got := run(t, newCall(t, "decode", f, "testdata/tone.opus", dir+"/"+tc.name))
		if v.Exit != 0 || readFile(t, dir+"/"+tc.name) != readFile(t, "testdata/"+tc.result) {
			t.Fatalf("%s: %+v", tc.name, v)
		}
		check(t, got, fields{"sample_rate": 8000, "channels": 1, "bits": 16, "frames": int64(800), "seconds": 0.1, "streams": 1, "silent": false})
	}
	if calls := readFile(t, data+"/calls"); !strings.Contains(calls, "--force-wav --quiet --rate=8000 -- ./testdata/tone.opus") {
		t.Error(calls)
	}
}

func TestText(t *testing.T) {
	fakeTools(t, "")
	dir := t.TempDir()
	for _, tc := range []struct {
		verb  string
		flags flags
		args  []string
		want  string
		left  string
	}{
		{"encode", flags{"dry-run": "true", "save-range": dir + "/r"}, []string{"testdata/tone.wav", dir + "/x.opus"}, "Would write ", ""},
		{"encode", nil, []string{"testdata/tone.wav", dir + "/x.opus"}, "0.1 s, channels 1", "x.opus"},
		{"decode", flags{"dry-run": "true"}, []string{"testdata/tone.opus", dir + "/x.wav"}, "Would write ", "x.opus"},
		{"decode", nil, []string{"testdata/tone.opus", dir + "/x.wav"}, "0.1 s, channels 1, 8000 Hz", "x.opus x.wav"},
		{"info", nil, []string{"testdata/tone.opus"}, "  title: \"Tone\"\n", "x.opus x.wav"},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.verb, tc.flags, tc.args...)
		call.JSON, call.Stdout = false, &stdout
		if v, _ := run(t, call); v.Exit != 0 || !strings.Contains(stdout.String(), tc.want) || names(t, dir) != tc.left {
			t.Errorf("%+v %q %s", v, stdout.String(), names(t, dir))
		}
	}
}

func TestPaths(t *testing.T) {
	fakeTools(t, "")
	wav := readFile(t, "testdata/tone.wav")
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "-", wav)
	for output, file := range map[string]string{"-x.opus": "-x.opus", "link/../y.opus": "real/y.opus", "a b.opus": "a b.opus"} {
		if v, data := run(t, newCall(t, "encode", flags{"dry-run": "true"}, "-", output)); v.Exit != 0 || data["overwrite"] != false {
			t.Errorf("dry run of %s: %+v", output, v)
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the dry run wrote %s", file)
		}
		if v, _ := run(t, newCall(t, "encode", nil, "-", output)); v.Exit != 0 {
			t.Errorf("%s: %+v", output, v)
		}
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, "encode", nil, "-", "none/../z.opus")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

func TestCompetingWriter(t *testing.T) {
	for _, taken := range []string{"x.opus", "r.txt"} {
		dir := t.TempDir()
		path := filepath.Join(dir, taken)
		fakeTools(t, `echo other > '`+path+`.new'; /bin/mv -f '`+path+`.new' '`+path+`'`)
		f := flags{"save-range": dir + "/r.txt"}
		call := newCall(t, "encode", f, "testdata/tone.wav", dir+"/x.opus")
		if v, _ := run(t, call); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
			t.Errorf("new %s: %+v", taken, v)
		}
		f["force"] = "true"
		if v, _ := run(t, call); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Errorf("replaced %s: %+v", taken, v)
		}
		if readFile(t, path) != "other\n" {
			t.Errorf("the other writer lost %s", taken)
		}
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
		for verb, input := range map[string]string{"encode": "tone.wav", "decode": "tone.opus", "info": "tone.opus"} {
			dir, marker := folder(t), filepath.Join(t.TempDir(), "started")
			fakeTools(t, `: > '`+marker+`'; exec /bin/sleep 60`)
			args := []string{dir + "/" + input, dir + "/old.wav"}
			if verb == "info" {
				args = args[:1]
			}
			call := newCall(t, verb, flags{"force": "true"}, args...)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		}
	}
}
