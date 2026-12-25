package rename

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/rename/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestFaults checks that no fault of the tool, and no other program, loses a file.
func TestFaults(t *testing.T) {
	for _, tc := range []struct {
		fault, text, verb string
		code              contract.Code
		after             map[string]string
	}{
		{"garbage", "", "replace", contract.Runtime, nil},
		{"bad-backup", "", "replace", contract.Runtime, nil},
		{"lone-backup", "", "replace", contract.Runtime, nil},
		{"silent", "", "apply", contract.Runtime, nil},
		{"silent", "", "copy", contract.Runtime, nil},
		{"silent", "", "link", contract.Runtime, nil},
		{"silent", "", "replace", contract.Runtime, nil},
		{"stderr", "", "apply", contract.Runtime, nil},
		{"truncate", "", "copy", contract.Runtime, nil},
		// The second new name appears during the run, so the first one is taken back.
		{"race", "b.jpg", "apply", client.CodeOutputConflict, map[string]string{"b.jpg": "other"}},
		{"race", "b.jpg", "copy", client.CodeOutputConflict, map[string]string{"b.jpg": "other"}},
		{"race", "b.jpg", "replace", client.CodeOutputConflict, map[string]string{"b.jpg": "other"}},
	} {
		t.Run(tc.fault+" "+tc.verb, func(t *testing.T) {
			dir := inFolder(t, map[string]string{"a.jpeg": "AAAA", "b.jpeg": "BBBB"})
			text := tc.text
			if text != "" {
				text = filepath.Join(dir, text)
			}
			useFake(t, tc.fault, text)
			refuses(t, newCall(t, tc.verb, jpg("force"), "a.jpeg", "b.jpeg"), tc.code, contract.ExitRuntime)
			want := map[string]string{"a.jpeg": "AAAA", "b.jpeg": "BBBB"}
			for name, content := range tc.after {
				want[name] = content
			}
			holds(t, want)
		})
	}
	for _, name := range []string{"a.jpg", "a.jpeg"} {
		t.Run("swap "+name, func(t *testing.T) {
			dir := inFolder(t, map[string]string{"a.jpeg": "new", "a.jpg": "old"})
			useFake(t, "swap", filepath.Join(dir, name))
			refuses(t, newCall(t, "replace", jpg("force"), "a.jpeg"), client.CodeOutputConflict, contract.ExitRuntime)
			var all []string
			entries, _ := os.ReadDir(".")
			for _, e := range entries {
				data, _ := os.ReadFile(e.Name())
				all = append(all, string(data))
			}
			for _, content := range []string{"new", "old", "other"} {
				if !strings.Contains(strings.Join(all, " "), content) {
					t.Errorf("%q is lost: %q", content, all)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "marker")
		useFake(t, "hang", marker)
		dir := inFolder(t, map[string]string{"a.jpeg": "A"})
		call := newCall(t, "apply", jpg(), "a.jpeg")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
		holds(t, map[string]string{"a.jpeg": "A"})
	}
}

func TestCallerEnvironmentStaysOut(t *testing.T) {
	useFake(t, "", "")
	seen := filepath.Join(t.TempDir(), "environment")
	t.Setenv("FAKE_ENV", seen)
	for _, name := range []string{"PERL5OPT", "PERL5LIB", "PERLLIB", "VERSION_CONTROL", "RENAME_VERSION_CONTROL", "SIMPLE_BACKUP_SUFFIX"} {
		t.Setenv(name, "from-the-caller")
	}
	inFolder(t, map[string]string{"a.jpeg": "A"})
	done(t, "preview", jpg(), "a.jpeg")
	data, err := os.ReadFile(seen)
	if err != nil || strings.Contains(string(data), "from-the-caller") || !strings.Contains(string(data), "LC_ALL=C\n") {
		t.Fatalf("the tool got %v %s", err, data)
	}
}
