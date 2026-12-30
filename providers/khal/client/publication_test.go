package client

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

func testRegistry(t *testing.T) contract.Registry {
	t.Helper()
	raw, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestAtomicBatchPublication(t *testing.T) {
	reg := testRegistry(t)

	t.Run("late-create-no-partial", func(t *testing.T) {
		dir := t.TempDir()
		first := dir + "/first.ics"
		second := dir + "/second.ics"
		plans := []destination{
			{out: platform.FileOutput{Path: first}, data: []byte("first")},
			{out: platform.FileOutput{Path: second}, data: []byte("second")},
		}
		// Another writer wins the second name after preflight.
		if err := os.WriteFile(second, []byte("other"), 0o600); err != nil {
			t.Fatal(err)
		}
		r, o := publishAll(t.Context(), provider.Call{JSON: true}, dir, plans)
		if r.Count != 0 || len(r.Outputs) != 0 || o == nil {
			t.Fatalf("expected empty result and error, got r=%+v o=%+v", r, o)
		}
		if got := reg.Decide(*o); got.Lead != contract.ConfirmationRequired || got.Exit != 2 {
			t.Fatalf("got verdict %+v, want CONFIRMATION_REQUIRED/2", got)
		}
		if _, err := os.Stat(first); !os.IsNotExist(err) {
			t.Fatalf("first file should not exist after rollback, err=%v", err)
		}
		if data, err := os.ReadFile(second); err != nil || string(data) != "other" {
			t.Fatalf("second file changed: %q %v", string(data), err)
		}
	})

	t.Run("late-modify-no-partial", func(t *testing.T) {
		dir := t.TempDir()
		first := dir + "/first.ics"
		second := dir + "/second.ics"
		if err := os.WriteFile(first, []byte("old-first"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(second, []byte("old-second"), 0o600); err != nil {
			t.Fatal(err)
		}
		info1, err := os.Lstat(first)
		if err != nil {
			t.Fatal(err)
		}
		info2, err := os.Lstat(second)
		if err != nil {
			t.Fatal(err)
		}
		plans := []destination{
			{out: platform.FileOutput{Path: first, Replace: true}, data: []byte("new-first"), old: previous{info: info1, data: []byte("old-first")}},
			{out: platform.FileOutput{Path: second, Replace: true}, data: []byte("new-second"), old: previous{info: info2, data: []byte("old-second")}},
		}
		time.Sleep(20 * time.Millisecond)
		if err := os.WriteFile(second, []byte("competing"), 0o600); err != nil {
			t.Fatal(err)
		}
		r, o := publishAll(t.Context(), provider.Call{JSON: true}, dir, plans)
		if r.Count != 0 || len(r.Outputs) != 0 || o == nil {
			t.Fatalf("expected empty result and error, got r=%+v o=%+v", r, o)
		}
		if got := reg.Decide(*o); got.Lead != "KHAL_OUTPUT_CONFLICT" || got.Exit != 1 {
			t.Fatalf("got verdict %+v, want KHAL_OUTPUT_CONFLICT/1", got)
		}
		for path, want := range map[string]string{first: "old-first", second: "competing"} {
			if data, err := os.ReadFile(path); err != nil || string(data) != want {
				t.Fatalf("%s: got %q (%v), want %q", path, string(data), err, want)
			}
		}
	})

	t.Run("umask-and-mode-preservation", func(t *testing.T) {
		dir := t.TempDir()
		fresh := dir + "/fresh.ics"
		existing := dir + "/existing.ics"
		if err := os.WriteFile(existing, []byte("old"), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(existing, 0o640); err != nil {
			t.Fatal(err)
		}
		info, err := os.Lstat(existing)
		if err != nil {
			t.Fatal(err)
		}
		oldUmask := syscall.Umask(0o077)
		defer syscall.Umask(oldUmask)
		plans := []destination{
			{out: platform.FileOutput{Path: fresh}, data: []byte("fresh")},
			{out: platform.FileOutput{Path: existing, Replace: true}, data: []byte("replaced"), old: previous{info: info, data: []byte("old")}},
		}
		r, o := publishAll(t.Context(), provider.Call{JSON: true}, dir, plans)
		if o != nil || r.Count != 2 {
			t.Fatalf("unexpected failure: r=%+v o=%+v", r, o)
		}
		if fi, err := os.Stat(fresh); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("fresh mode: %v %v, want 0600", fi, err)
		}
		if fi, err := os.Stat(existing); err != nil || fi.Mode().Perm() != 0o640 {
			t.Fatalf("existing mode: %v %v, want 0640", fi, err)
		}
	})
}
