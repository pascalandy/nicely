package mkvtoolnix

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/mkvtoolnix/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestMissingProgram(t *testing.T) {
	s := tool(t, "")
	t.Setenv("PATH", t.TempDir())
	put(t, s.dir+"/old", "old")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	input := s.dir + "/a.mkv"
	for _, output := range []string{s.dir + "/x", s.dir + "/old"} {
		providertest.Refuses(t, Provider, newCall(t, "merge", nil, output, input), want, s.dir)
		providertest.Refuses(t, Provider, newCall(t, "append", nil, output, input, input), want, s.dir)
		providertest.Refuses(t, Provider, newCall(t, "join", nil, output, input, input), want, s.dir)
		providertest.Refuses(t, Provider, newCall(t, "split", flags{"size": "1k"}, input, output), want, s.dir)
	}
	for verb, args := range map[string][]string{"inspect": {input}, "types": nil, "languages": nil, "stereo-modes": nil, "audio-emphases": nil, "features": nil} {
		if v, _ := run(t, newCall(t, verb, nil, args...)); v != want {
			t.Errorf("%s: %+v", verb, v)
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
		for _, verb := range []string{"merge", "split"} {
			marker := filepath.Join(t.TempDir(), "started")
			s := tool(t, `case "$1" in -J) ;; *) : > '`+marker+`'; exec /bin/sleep 60;; esac`)
			call := newCall(t, "merge", flags{"force": "true"}, put(t, s.dir+"/old", "old"), s.dir+"/a.mkv")
			if verb == "split" {
				call = newCall(t, "split", flags{"size": "1k"}, s.dir+"/a.mkv", s.dir+"/p")
			}
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{s.dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		}
	}
}

// TestOtherWriter lets another program write the output while mkvmerge runs.
func TestOtherWriter(t *testing.T) {
	conflict := contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		verb, target, old string
		flags             flags
		want              contract.Verdict
	}{
		"new":             {"merge", "x", "", nil, refusal(contract.ConfirmationRequired)},
		"new, forced":     {"merge", "x", "", flags{"force": "true"}, conflict},
		"old, forced":     {"merge", "x", "old", flags{"force": "true"}, conflict},
		"old part":        {"split", "x-002.mkv", "old", flags{"size": "1k", "force": "true"}, conflict},
		"new part":        {"split", "x-001.mkv", "", flags{"size": "1k", "force": "true"}, conflict},
		"part of a split": {"split", "x-002.mkv", "", flags{"size": "1k"}, conflict},
	} {
		t.Run(name, func(t *testing.T) {
			s := tool(t, `case "$1" in -J) ;; *) echo other > "$TARGET";; esac`)
			t.Setenv("TARGET", s.dir+"/"+tc.target)
			if tc.old != "" {
				put(t, s.dir+"/"+tc.target, tc.old)
			}
			args := []string{s.dir + "/x", s.dir + "/a.mkv"}
			if tc.verb == "split" {
				args = []string{args[1], args[0] + ".mkv"}
			}
			v, _ := run(t, newCall(t, tc.verb, tc.flags, args...))
			raw, _ := os.ReadFile(s.dir + "/" + tc.target)
			if v != tc.want || string(raw) != "other\n" {
				t.Errorf("%+v %q %s", v, raw, names(t, s.dir))
			}
		})
	}
}

// TestSplitAgain replaces the parts that it makes, and leaves the higher numbers of an older run.
func TestSplitAgain(t *testing.T) {
	s := tool(t, "")
	for _, n := range []string{"1", "2", "3"} {
		put(t, s.dir+"/x%03d-00"+n+".%d", "old")
	}
	v, data := run(t, newCall(t, "split", flags{"size": "1k", "force": "true"}, s.dir+"/a.mkv", s.dir+"/x%03d.%d"))
	first, _ := os.ReadFile(s.dir + "/x%03d-001.%d")
	last, _ := os.ReadFile(s.dir + "/x%03d-003.%d")
	if v.Exit != 0 || data["part_count"] != 2 || string(first) != film("matroska", 1, 2) || string(last) != "old" {
		t.Errorf("%+v %v %s", v, data, names(t, s.dir))
	}
}

// TestFewerParts refuses a split that gives fewer parts than the call asks for. The fake always makes two.
func TestFewerParts(t *testing.T) {
	for name, tc := range map[string]struct {
		flags flags
		ok    bool
	}{
		"at": {flags{"at": "1s"}, true}, "at, missing": {flags{"at": "0.5s,1s"}, false},
		"parts": {flags{"parts": "0s-1s,1.5s-"}, true}, "parts, missing": {flags{"parts": "0s-0.5s,1s-1.2s,1.5s-"}, false},
		"joined": {flags{"parts": "0s-1s,+1.5s-"}, true}, "joined, missing": {flags{"parts": "0s-0.5s,+1s-1.2s,1.5s-"}, false},
		"chapters": {flags{"chapters": "2"}, true}, "all chapters": {flags{"chapters": "all"}, true}, "chapter at 0": {flags{"chapters": "1"}, false}, "duration": {flags{"duration": "0.1s"}, true},
	} {
		s := tool(t, "")
		v, _ := run(t, newCall(t, "split", tc.flags, s.dir+"/a.mkv", s.dir+"/x.mkv"))
		if tc.ok != (v.Exit == 0) || !tc.ok && (v != refusal(client.CodeNoContent) || names(t, s.dir) != "a.mkv") {
			t.Errorf("%s: %+v %s", name, v, names(t, s.dir))
		}
	}
}

// TestSplitOverHardLinks replaces two parts that were one file. The first replacement changes the metadata of the second.
func TestSplitOverHardLinks(t *testing.T) {
	s := tool(t, "")
	put(t, s.dir+"/x-001.mkv", "old")
	if err := os.Link(s.dir+"/x-001.mkv", s.dir+"/x-002.mkv"); err != nil {
		t.Fatal(err)
	}
	v, data := run(t, newCall(t, "split", flags{"size": "1k", "force": "true"}, s.dir+"/a.mkv", s.dir+"/x.mkv"))
	last, _ := os.ReadFile(s.dir + "/x-002.mkv")
	if v.Exit != 0 || data["part_count"] != 2 || string(last) == "old" {
		t.Errorf("%+v %v %s", v, data, names(t, s.dir))
	}
}
