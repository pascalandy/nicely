package khard

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/khard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestBookAncestor(t *testing.T) {
	for _, op := range []string{"move", "remove"} {
		t.Run(op, func(t *testing.T) {
			root := t.TempDir()
			alias := root + "/alias"
			if err := os.Symlink(root, alias); err != nil {
				t.Fatal(err)
			}
			src, dst := alias+"/source", alias+"/target"
			for _, d := range []string{src, dst} {
				if err := os.Mkdir(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(src+"/a.vcf", []byte(sample), 0o600); err != nil {
				t.Fatal(err)
			}
			c := testCall(t, root)
			c.Path = "khard " + op
			c.Flags = map[string]string{"force": "true"}
			args := func(book, out string) []string {
				if op == "move" {
					return []string{book, dst, "Alice", out}
				}
				return []string{book, "Alice", out}
			}
			fake(t, `root=${2%/*}
case "$3" in
filename) echo "$root/source/a.vcf" ;;
move) /bin/mv "$root/source/a.vcf" "$root/target/test.vcf" ;;
remove) /bin/rm "$root/source/a.vcf" ;;
esac`)
			t.Setenv("TMPDIR", alias)
			out := alias + "/result"
			c.Args = args(src, out)
			if o := handle(t.Context(), c); len(o.Errors) > 0 {
				t.Fatal(o)
			}
			empty := root + "/result"
			if op == "move" {
				if data, err := os.ReadFile(empty + "/target/test.vcf"); err != nil || string(data) != sample {
					t.Fatal(string(data), err)
				}
				empty += "/source"
			}
			if entries, err := os.ReadDir(empty); err != nil || len(entries) != 0 {
				t.Fatal(entries, err)
			}
			if data, err := os.ReadFile(src + "/a.vcf"); err != nil || string(data) != sample {
				t.Fatal(string(data), err)
			}
			if err := os.Symlink(src, root+"/linked"); err != nil {
				t.Fatal(err)
			}
			refuse := func(a []string) {
				t.Helper()
				c.Args = a
				providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, root)
			}
			c.Args = args(src, out)
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeOutputExists, Exit: 2}, root)
			refuse(args(src, root+"/source/nested"))
			refuse(args(alias+"/linked/", alias+"/new"))
			refuse(args(src, alias+"/linked"))
			if op == "move" {
				refuse([]string{src, root + "/source", "Alice", alias + "/new"})
				refuse(args(src, root+"/target/nested"))
			}
			t.Setenv("TMPDIR", root+"/source")
			refuse(args(src, alias+"/new"))
			t.Setenv("TMPDIR", alias)
			if err := os.Symlink(src+"/a.vcf", src+"/link.vcf"); err != nil {
				t.Fatal(err)
			}
			refuse(args(src, alias+"/new"))
		})
	}
}
