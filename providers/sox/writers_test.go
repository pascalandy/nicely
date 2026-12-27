package sox

import (
	"context"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/sox/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
	"golang.org/x/sys/unix"
)

// TestLateWriter lets another program write into the output while sox decodes the input.
func TestLateWriter(t *testing.T) {
	conflict := contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		verb, output string
		flags        flags
		args         []string
	}{
		{"convert", "old.wav", nil, []string{"tone.wav", "old.wav"}},
		{"spectrogram", "old.wav", nil, []string{"tone.wav", "old.wav"}},
		{"noise profile", "old.wav", nil, []string{"tone.wav", "old.wav"}},
		{"convert", "new.wav", nil, []string{"tone.wav", "new.wav"}},
		{"split", "p01.wav", flags{"silence": "1"}, []string{"tone.wav", "p%2n.wav"}},
	} {
		tool(t, `case "$all" in *' -t s32 '*) echo other > '`+tc.output+`';; esac`)
		dir := inputs(t)
		f := flags{"force": "true"}
		for name, value := range tc.flags {
			f[name] = value
		}
		v, _ := run(t, newCall(t, tc.verb, f, nil, tc.args...))
		if raw, _ := os.ReadFile(tc.output); string(raw) != "other\n" || v != conflict || strings.Contains(names(t, dir), ".ncly") {
			t.Errorf("%s %s: %+v %q", tc.verb, tc.output, v, raw)
		}
	}
}

func TestFolder(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	if err := os.Mkdir("closed", 0o500); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() == 0 {
		t.Fatal("run the tests as a user")
	}
	refuses(t, newCall(t, "convert", nil, nil, "tone.wav", "closed/x.wav"), usage(contract.UsageInvalid), dir)
}

func TestReplace(t *testing.T) {
	tool(t, "")
	inputs(t)
	call := newCall(t, "convert", flags{"force": "true", "dry-run": "true"}, nil, "tone.wav", "old.wav")
	if v, data := run(t, call); v.Exit != 0 || data["overwrite"] != true || data["pending_checks"] == nil {
		t.Errorf("%+v %v", v, data)
	}
	if raw, _ := os.ReadFile("old.wav"); string(raw) != "old" {
		t.Errorf("the dry run wrote %q", raw)
	}
	delete(call.Flags, "dry-run")
	if v, _ := run(t, call); v.Exit != 0 {
		t.Errorf("%+v", v)
	}
	if raw, _ := os.ReadFile("old.wav"); string(raw) != "tone\n" {
		t.Errorf("got %q", raw)
	}
}

// TestPartialSplit occupies the second part only.
func TestPartialSplit(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	writeFile(t, "p02.wav", "old")
	call := newCall(t, "split", flags{"silence": "1"}, nil, "tone.wav", "p%2n.wav")
	refuses(t, call, usage(contract.ConfirmationRequired), dir)
	call.Flags["force"], call.Flags["dry-run"] = "true", "true"
	if v, data := run(t, call); v.Exit != 0 || data["files"] != 2 || data["overwrite"] != true {
		t.Errorf("%+v %v", v, data)
	}
}

// TestLateSplit lets another program replace a part during the work, also by a copy that keeps its old time.
func TestLateSplit(t *testing.T) {
	conflict := contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}
	for name, late := range map[string]string{"new": "echo late > p02.wav", "old time": "echo late > p02.wav; /usr/bin/touch -d 2001-01-01 p02.wav"} {
		tool(t, late)
		inputs(t)
		writeFile(t, "p02.wav", "old")
		v, _ := run(t, newCall(t, "split", flags{"silence": "1", "force": "true"}, nil, "tone.wav", "p%2n.wav"))
		if raw, _ := os.ReadFile("p02.wav"); v != conflict || string(raw) != "late\n" {
			t.Errorf("%s: %+v %q", name, v, raw)
		}
	}
}

func TestNames(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	for _, folder := range []string{"-dir", "sub", "sub/deep"} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("sub/deep", "link"); err != nil {
		t.Fatal(err)
	}
	old := unix.Umask(0o077)
	defer unix.Umask(old)
	for _, name := range []string{"-n.wav", "a*b.wav", "|x.wav", "bass.wav", "%n.wav", "a\nb.wav", "-dir/x.wav", "link/../y.wav", "[a] 'b'.wav"} {
		writeFile(t, name, "tone\n")
		if v, _ := run(t, newCall(t, "convert", nil, nil, name, name+".wav")); v.Exit != 0 {
			t.Errorf("%q: %+v", name, v)
			continue
		}
		if info, err := os.Stat(name + ".wav"); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%q: %v %v", name, info, err)
		}
	}
	missing := newCall(t, "convert", nil, nil, "none/../tone.wav", "z.wav")
	refuses(t, missing, usage(contract.UsageInvalid), dir)
}

func TestComments(t *testing.T) {
	log := tool(t, "")
	inputs(t)
	t.Setenv("COMMENTS", "Title=Été")
	v, data := run(t, newCall(t, "convert", nil, nil, "tone.wav", "x.mp3"))
	lines, _ := os.ReadFile(log)
	if v.Exit != 0 || data["comments_kept"] != true || !strings.Contains(string(lines), "--comment Title=\xc9t\xe9 ") {
		t.Errorf("%+v %v\n%s", v, data, lines)
	}
	t.Setenv("COMMENTS", "")
	refuses(t, newCall(t, "convert", nil, lists{"comment": {"A=1"}}, "tone.wav", "x.wav"), usage(contract.UsageInvalid), t.TempDir())
}

func TestCancel(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		dir := inputs(t)
		marker := t.TempDir() + "/started"
		tool(t, `echo x > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "convert", nil, nil, "tone.wav", "x.wav")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return Provider.Handlers[call.Path](ctx, call)
		})
	}
}

func TestSplitLinkedOutputs(t *testing.T) {
	tool(t, "")
	inputs(t)
	writeFile(t, "p01.wav", "old")
	if err := os.Link("p01.wav", "p02.wav"); err != nil {
		t.Fatal(err)
	}
	v, _ := run(t, newCall(t, "split", flags{"silence": "1", "force": "true"}, nil, "tone.wav", "p%2n.wav"))
	if v.Exit != 0 {
		t.Fatal(v)
	}
	for _, name := range []string{"p01.wav", "p02.wav"} {
		if b, e := os.ReadFile(name); e != nil || string(b) == "old" {
			t.Fatalf("%s %q %v", name, b, e)
		}
	}
}
