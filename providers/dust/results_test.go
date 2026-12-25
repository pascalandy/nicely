package dust

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestIncompleteMeasureIsReported(t *testing.T) {
	fake(t, `echo 'Did not have permissions for directories: ./a
b, ./c' >&2
`+prints(`{"size":"9000B","name":".","children":[{"size":"8000B","name":"./a\nb","children":[]},{"size":"1B","name":"./x`+"\uFFFD"+`","children":[]}]}`))
	var stdout bytes.Buffer
	got := data(t, run(provider.Call{Path: "dust measure", Flags: map[string]string{"number-of-lines": "2"}, Printer: testPrinter(t), Stdout: &stdout}))
	if got["complete"] != false || len(got["problems"].([]string)) != 1 || got["non_utf8"] != 1 || got["limit_reached"] != true || got["total_bytes"] != int64(9000) {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{`"./a\nb"`, "Total: ", "--number-of-lines", "Did not have permissions"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("no %q in %q", want, stdout.String())
		}
	}
}

// TestInputNeverBecomesAnOption reads the words and the config folder that dust receives.
func TestInputNeverBecomesAnOption(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, `printf '%s\n' "$@" "$HOME" "$XDG_CONFIG_HOME" > "`+seen+`"
`+prints(`{"size":"0B","name":".","children":[]}`))
	t.Chdir(t.TempDir())
	write(t, "-list", "-file\n")
	write(t, "-file", "")
	for _, tc := range []struct {
		args  []string
		flags map[string]string
		want  []string
		end   string
	}{
		{[]string{"-file"}, map[string]string{"mtime": "-1", "ignore-hidden": "true", "ignore-all-in-file": "-list", "time": "accessed"}, []string{"--mtime=-1", "--ignore-hidden", "--ignore-all-in-file=./-list", "--filter=-x", "--filetime=a", "--full-paths", "--print-errors"}, "\n--\n-file\n/dev/null\n/dev/null\n"},
		{nil, map[string]string{"files-from": "-list"}, []string{"--files-from=./-list"}, "\n--\n/dev/null\n/dev/null\n"},
	} {
		data(t, run(provider.Call{Path: "dust times", Args: tc.args, Printer: testPrinter(t), JSON: true, Flags: tc.flags, Lists: map[string][]string{"filter": {"-x"}}}))
		got, err := os.ReadFile(seen)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(got), want+"\n") {
				t.Errorf("no %s in %q", want, got)
			}
		}
		if !strings.HasSuffix(string(got), tc.end) {
			t.Errorf("the paths must follow --, without a config: %q", got)
		}
	}
}

// TestKindDropsTheOther measures a file, a folder, and a link to that folder.
func TestKindDropsTheOther(t *testing.T) {
	fake(t, prints(`{"size":"9B","name":"top","children":[{"size":"5B","name":"top/file","children":[]},{"size":"3B","name":"top/dir","children":[]},{"size":"1B","name":"top/link","children":[]}]}`))
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("top/dir", 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, "top/file", "12345")
	if err := os.Symlink("dir", "top/link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, follow string
		want         int
	}{{"dust folders", "false", 1}, {"dust folders", "true", 2}, {"dust files", "false", 2}, {"dust files", "true", 1}, {"dust measure", "false", 3}} {
		got := data(t, run(provider.Call{Path: tc.path, Args: []string{"top"}, Flags: map[string]string{"dereference-links": tc.follow}, Printer: testPrinter(t), JSON: true}))
		if got["count"] != tc.want || got["total_bytes"] != int64(9) {
			t.Errorf("%s dereference-links=%s: got %+v", tc.path, tc.follow, got)
		}
	}
}

func TestTypesAndTimes(t *testing.T) {
	fake(t, prints(`{"size":"9B","name":"(total)","children":[{"size":"5B","name":".txt","children":[]},{"size":"4B","name":"(others)","children":[]}]}`))
	var stdout bytes.Buffer
	got := data(t, run(provider.Call{Path: "dust types", Printer: testPrinter(t), Stdout: &stdout}))
	if got["count"] != 1 || got["others_bytes"] != int64(4) || got["limit_reached"] != true {
		t.Fatalf("got %+v", got)
	}
	fake(t, prints(`{"size":"86400B","name":".","children":[{"size":"86400B","name":"./a","children":[]},{"size":"0B","name":"./b","children":[]}]}`))
	got = data(t, run(provider.Call{Path: "dust times", Printer: testPrinter(t), Stdout: &stdout}))
	entries := got["entries"].([]fields)
	if _, dated := entries[1]["newest"]; dated || got["newest"] != "1970-01-02T00:00:00Z" || entries[0]["newest"] != got["newest"] {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(stdout.String(), "Newest: 1970-01-02T00:00:00Z") {
		t.Fatalf("stdout %q", stdout.String())
	}
	fake(t, prints(`{"size":"3","name":".","children":[{"size":"3","name":"./a","children":[]}]}`))
	got = data(t, run(provider.Call{Path: "dust count", Printer: testPrinter(t), Stdout: &stdout}))
	if got["total_files"] != int64(3) || !strings.Contains(stdout.String(), "Files: 3") {
		t.Fatalf("got %+v", got)
	}
}

func TestCancellation(t *testing.T) {
	kept := write(t, filepath.Join(t.TempDir(), "kept"), "kept")
	marker := filepath.Join(t.TempDir(), "started")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.signal.String(), func(t *testing.T) {
			_ = os.Remove(marker)
			fake(t, `: > "`+marker+`"
exec /bin/sleep 10
`)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{kept}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers["dust measure"](ctx, provider.Call{Path: "dust measure", JSON: true, Printer: testPrinter(t)})
			})
		})
	}
}
