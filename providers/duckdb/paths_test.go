package duckdb

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestPaths(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	tool(t, "")
	dir := folder(t)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"real/a.db", "-a.db"} {
		if err := os.WriteFile(name, []byte(database), 0o644); err != nil { //nolint:gosec // The copy must not take this mode.
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ input, output, file string }{{"link/../a.db", "link/../x", "real/x"}, {"-a.db", "-x", "-x"}} {
		for _, dry := range []string{"true", "false"} {
			call := find(t, "dump").call(t, dir)
			call.Args, call.Flags = []string{tc.input, tc.output}, flags{"dry-run": dry}
			if v, _ := run(t, call); v != (contract.Verdict{}) {
				t.Errorf("%s dry=%s: %+v", tc.output, dry, v)
			}
			info, err := os.Stat(tc.file)
			if (err == nil) != (dry == "false") || err == nil && info.Mode().Perm() != 0o600 {
				t.Errorf("%s dry=%s: %v %v", tc.output, dry, info, err)
			}
		}
	}
	for _, args := range [][]string{{"none/../a.db", "y"}, {"a.db", "none/../y"}} {
		call := find(t, "dump").call(t, dir)
		call.Args = args
		code := client.CodeFileNotFound
		if args[1] != "y" {
			code = contract.UsageInvalid
		}
		refuses(t, call, refusal(code), filepath.Join(dir, "real"))
	}
}
