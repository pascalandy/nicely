package hledger

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/hledger/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("real/-book", []byte("; sample\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "exit 1")
	call := provider.Call{Path: "hledger catchup", Printer: testPrinter(t)}
	for _, pair := range [][]string{{"link/../-book", "real/-book"}, {"missing/../real/-book", "out"}} {
		call.Args = pair
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.Invalid, Exit: 2}, dir)
	}
	t.Chdir(filepath.Join(dir, "real"))
	fake(t, "case \"$*\" in *journal:./-book*) echo assets;; *) exit 1;; esac")
	call.Path = "hledger accounts"
	call.Args = []string{"-book"}
	if v := registry(t).Decide(handle(t.Context(), call)); v.Exit != 0 {
		t.Fatal(v)
	}
}

func TestCheckpoint(t *testing.T) {
	src := write(t, "data.journal", "; sample\n")
	dest := src + ".dates"
	call := provider.Call{Path: "hledger catchup", Args: []string{src, dest}, Printer: testPrinter(t)}
	for _, date := range []string{"truncated", "2024-01-01"} {
		fake(t, "for arg do case \"$arg\" in */data.journal) echo "+date+" > \"\u0024{arg%/*}/.latest.data.journal\";; esac; done")
		v := registry(t).Decide(handle(t.Context(), call))
		if date == "truncated" {
			if v.Lead != contract.Runtime {
				t.Fatal(v)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("published malformed checkpoint")
			}
		} else if b, err := os.ReadFile(dest); err != nil || string(b) != date+"\n" || v.Exit != 0 {
			t.Fatal(err, v)
		}
	}
}
