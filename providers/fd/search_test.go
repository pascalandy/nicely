package fd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/fd/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestInputNeverBecomesAnOption reads the words that fd receives.
func TestInputNeverBecomesAnOption(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, `printf '%s\n' "$@" > "`+seen+`"`)
	t.Chdir(t.TempDir())
	if err := os.Mkdir("-dir", 0o700); err != nil {
		t.Fatal(err)
	}
	data(t, run(provider.Call{
		Path: "fd find", Args: []string{"-dash", "-dir"}, Printer: testPrinter(t), JSON: true,
		Flags: map[string]string{"size": "-1k", "hidden": "true"}, Lists: map[string][]string{"exclude": {"-x"}},
	}))
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
	for _, want := range []string{"--hidden", "--size=-1k", "--exclude=-x", "--search-path=-dir"} {
		if !strings.Contains(string(got), want+"\n") {
			t.Errorf("no %s in %q", want, words)
		}
	}
	if tail := strings.Join(words[len(words)-2:], " "); tail != "-- -dash" {
		t.Errorf("the pattern must follow --: %q", words)
	}
}

func TestListDescribesTheLinkItself(t *testing.T) {
	fake(t, `printf './folder/\0./link\0./one.txt\0./gone\0'`)
	t.Chdir(t.TempDir())
	write(t, "one.txt", "12345")
	write(t, "folder/two.txt", "")
	if err := os.Symlink("one.txt", "link"); err != nil {
		t.Fatal(err)
	}
	got := data(t, run(provider.Call{Path: "fd list", Printer: testPrinter(t), JSON: true}))
	if got["count"] != 3 || got["total_size_bytes"] != int64(5) || got["search_errors"] != 1 {
		t.Fatalf("got %+v", got)
	}
	entries := got["entries"].([]client.Entry)
	if entries[0].Path != "./folder" || entries[0].Type != "directory" || entries[1].Type != "symlink" || entries[1].Target != "one.txt" {
		t.Fatalf("got %+v", entries)
	}
}

func TestCancellation(t *testing.T) {
	kept := filepath.Join(t.TempDir(), "kept")
	marker := filepath.Join(t.TempDir(), "started")
	write(t, kept, "kept")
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
				return Provider.Handlers["fd find"](ctx, provider.Call{Path: "fd find", JSON: true, Printer: testPrinter(t)})
			})
		})
	}
}
