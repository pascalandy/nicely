package khard

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/khard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPathEdgeCases(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, d := range []string{"real/sub", "-src", "-dst"} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"-card.vcf":      sample,
		"real/-card.vcf": sample,
		"-person.yaml":   "First name: Alice\n",
		"real/-conf":     "[addressbooks]\n[[Local]]\npath = ./-src\n",
		"-src/a.vcf":     sample,
		"real/occupied":  "keep",
	} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wantUsage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}

	// Missing parent followed by .. refused on reads and in both modes on writes.
	fake(t, "exit 9")
	c := testCall(t, t.TempDir())
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"khard list", []string{"missing/../real/-conf"}},
		{"khard show", []string{"missing/../-card.vcf"}},
	} {
		c.Path, c.Args, c.Flags = tc.path, tc.args, nil
		assertFail(t, handle(t.Context(), c), contract.UsageInvalid, contract.ExitUsage)
	}
	for _, tc := range []struct {
		path  string
		args  []string
		flags map[string]string
		want  contract.Verdict
	}{
		{"khard export", []string{"missing/../-card.vcf", "out.vcf"}, nil, wantUsage},
		{"khard export", []string{"-card.vcf", "missing/../out.vcf"}, nil, wantUsage},
		{"khard new", []string{"missing/../-person.yaml", "out.vcf"}, nil, wantUsage},
		{"khard new", []string{"-person.yaml", "missing/../out.vcf"}, nil, wantUsage},
		{"khard copy", []string{"-card.vcf", "missing/../out.vcf"}, nil, wantUsage},
		{"khard move", []string{"missing/../-src", "-dst", "Alice", "out"}, map[string]string{"force": "true"}, wantUsage},
		{"khard move", []string{"-src", "-dst", "Alice", "missing/../out"}, map[string]string{"force": "true"}, wantUsage},
		{"khard remove", []string{"missing/../-src", "Alice", "out"}, map[string]string{"force": "true"}, wantUsage},
		{"khard remove", []string{"-src", "Alice", "missing/../out"}, map[string]string{"force": "true"}, wantUsage},
		{"khard remove", []string{"-src", "Alice", "link/../occupied"}, map[string]string{"force": "true"}, contract.Verdict{Lead: client.CodeOutputExists, Exit: contract.ExitUsage}},
	} {
		c.Path, c.Args, c.Flags = tc.path, tc.args, tc.flags
		providertest.Refuses(t, Provider, c, tc.want, dir)
	}

	// Symlink followed by .. and leading "-" filenames succeed on reads.
	fake(t, `[ "$1" = -c ] && [ "$2" = "link/../-conf" ] || exit 9
printf 'test\tAlice\tLocal\n'`)
	c.Path, c.Args, c.Flags = "khard list", []string{"link/../-conf"}, nil
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("list link/.. failed: %+v", o)
	}
	fake(t, `[ "$1" = -c ] && [ "$2" = "./-conf" ] || exit 9
printf 'test\tAlice\tLocal\n'`)
	if err := os.WriteFile("-conf", []byte("[addressbooks]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"-conf"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("list leading dash failed: %+v", o)
	}
	fake(t, "printf '%s' '"+sample+"'")
	c.Path, c.Args = "khard show", []string{"link/../-card.vcf"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("show link/.. failed: %+v", o)
	}

	// Symlink followed by .. and leading "-" filenames succeed in both modes on writes.
	fake(t, "for last do :; done\nprintf '%s' '"+sample+"' > \"$last\"")
	c.Path, c.Args = "khard export", []string{"-card.vcf", "link/../-out.vcf"}
	c.Flags = map[string]string{"dry-run": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("export dry-run link/.. failed: %+v", o)
	}
	if _, err := os.Stat("real/-out.vcf"); !os.IsNotExist(err) {
		t.Fatalf("dry-run created output: %v", err)
	}
	c.Flags = nil
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("export link/.. failed: %+v", o)
	}
	if got, err := os.ReadFile("real/-out.vcf"); err != nil || string(got) != sample {
		t.Fatalf("unexpected exported file: %q %v", string(got), err)
	}

	fake(t, `root=${2%/*}
case "$3" in
filename) echo "$root/source/a.vcf" ;;
move) /bin/mv "$root/source/a.vcf" "$root/target/test.vcf" ;;
remove) /bin/rm "$root/source/a.vcf" ;;
esac`)
	c.Path, c.Args = "khard move", []string{"-src", "-dst", "Alice", "link/../-moved"}
	c.Flags = map[string]string{"force": "true", "dry-run": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("move dry-run link/.. failed: %+v", o)
	}
	if _, err := os.Stat("real/-moved"); !os.IsNotExist(err) {
		t.Fatalf("move dry-run created output: %v", err)
	}
	c.Flags = map[string]string{"force": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("move link/.. failed: %+v", o)
	}
	if got, err := os.ReadFile("real/-moved/target/test.vcf"); err != nil || string(got) != sample {
		t.Fatalf("unexpected moved file: %q %v", string(got), err)
	}
}

func TestUmask077(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)

	dir := t.TempDir()
	src, dst := dir+"/source", dir+"/target"
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cardPath, yamlPath := src+"/a.vcf", dir+"/person.yaml"
	if err := os.WriteFile(cardPath, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cardPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(yamlPath, []byte("First name: Alice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(yamlPath, 0o644); err != nil {
		t.Fatal(err)
	}

	freshNew := "BEGIN:VCARD\nVERSION:3.0\nUID:fresh-new\nFN:Alice\nEND:VCARD\n"
	freshCopy := "BEGIN:VCARD\nVERSION:3.0\nUID:fresh-copy\nFN:Alice\nEND:VCARD\n"
	fake(t, `root=${2%/*}
case "$3" in
show) for last do :; done; printf '%s' '`+sample+`' > "$last" ;;
new) printf '%s' '`+freshNew+`' > "$root/target/new.vcf" ;;
copy) printf '%s' '`+freshCopy+`' > "$root/target/copy.vcf" ;;
filename) echo "$root/source/a.vcf" ;;
move) /bin/mv "$root/source/a.vcf" "$root/target/test.vcf" ;;
remove) /bin/rm "$root/source/a.vcf" ;;
esac`)

	c := testCall(t, dir)
	for _, tc := range []struct {
		op    string
		args  []string
		flags map[string]string
		out   string
		want  string
	}{
		{"export", []string{cardPath, dir + "/out-export.vcf"}, nil, dir + "/out-export.vcf", sample},
		{"new", []string{yamlPath, dir + "/out-new.vcf"}, nil, dir + "/out-new.vcf", freshNew},
		{"copy", []string{cardPath, dir + "/out-copy.vcf"}, nil, dir + "/out-copy.vcf", freshCopy},
		{"move", []string{src, dst, "Alice", dir + "/out-move"}, map[string]string{"force": "true"}, dir + "/out-move", ""},
		{"remove", []string{src, "Alice", dir + "/out-remove"}, map[string]string{"force": "true"}, dir + "/out-remove", ""},
	} {
		c.Path, c.Args, c.Flags = "khard "+tc.op, tc.args, tc.flags
		if o := handle(t.Context(), c); len(o.Errors) != 0 {
			t.Fatalf("%s failed: %+v", tc.op, o)
		}
		if tc.want != "" {
			got, err := os.ReadFile(tc.out)
			if err != nil || string(got) != tc.want {
				t.Fatalf("%s output: got %q (%v), want %q", tc.op, string(got), err, tc.want)
			}
			if tc.op == "copy" && strings.Contains(string(got), "UID:test\n") {
				t.Fatalf("copy preserved source UID: %q", string(got))
			}
		}
		err := filepath.WalkDir(tc.out, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := os.Lstat(p)
			if err != nil {
				return err
			}
			if info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s: %s has mode %o (expected no group/other bits)", tc.op, p, info.Mode().Perm())
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s walk: %v", tc.op, err)
		}
	}
}

func TestBareCRRejected(t *testing.T) {
	dir := t.TempDir()
	bad := dir + "/cr.vcf"
	if err := os.WriteFile(bad, []byte("BEGIN:VCARD\nVERSION:3.0\rFN:Alice\nEND:VCARD\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "exit 9")
	c := testCall(t, dir)
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	c.Path, c.Args = "khard show", []string{bad}
	assertFail(t, handle(t.Context(), c), contract.UsageInvalid, contract.ExitUsage)
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"khard export", []string{bad, dir + "/out.vcf"}},
		{"khard copy", []string{bad, dir + "/out.vcf"}},
	} {
		c.Path, c.Args = tc.path, tc.args
		providertest.Refuses(t, Provider, c, want, dir)
	}
}
