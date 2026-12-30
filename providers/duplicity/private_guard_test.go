package duplicity

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateGuard(t *testing.T) {
	c, _ := fixture(t, `for last in "$@"; do :; done
/bin/mkdir "$last/sub"
printf saved > "$last/sub/item"
/bin/chmod 755 "$last" "$last/sub"
/bin/chmod 644 "$last/sub/item"
echo 'Duplicity backup complete.'`)
	providertest.PrivateOutput(t, Provider, "duplicity restore", c, c.Args[1])
}

func assertNoGroupOtherBits(t *testing.T, root string) {
	t.Helper()
	if err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err == nil && info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: mode %o leaks group/other bits", name, info.Mode().Perm())
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRestorePrivate(t *testing.T) {
	for _, path := range []string{"", "sub/item"} {
		c, _ := fixture(t, `for last in "$@"; do :; done
case "$last" in
 */item) file="$last" ;;
 *) /bin/mkdir "$last/sub"; /bin/chmod 755 "$last" "$last/sub"; file="$last/sub/item" ;;
esac
printf saved > "$file"
/bin/chmod 644 "$file"
echo 'Duplicity backup complete.'`)
		c.Flags["path"] = path
		c.Stdout = &bytes.Buffer{}
		if out := handle(t.Context(), c); len(out.Errors) > 0 {
			t.Fatal(out)
		}
		dir := c.Args[1]
		file := "sub/item"
		if path != "" {
			file = "item"
		}
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || string(data) != "saved" {
			t.Fatal(string(data), err)
		}
		assertNoGroupOtherBits(t, dir)
	}
}

func TestUmask077ForBackupAndCleanup(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })

	// Backup with 0644 source file produces 0700/0600 output tree.
	c, dir := fixture(t, `for last in "$@"; do :; done
if [ "$1" = restore ]; then
 /bin/mkdir -p "$last"
 printf payload > "$last/item"
 echo 'Duplicity backup complete.'
 exit 0
fi
out="${last#file://}"
printf manifest > "$out/duplicity-full.20231114T221320Z.manifest"
/bin/chmod 644 "$out/duplicity-full.20231114T221320Z.manifest"
printf 'SourceFiles 1\nErrors 0\nDuplicity backup complete.\n'`)
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "item"), []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(src, "item"), 0o644); err != nil {
		t.Fatal(err)
	}
	emptyRepo := filepath.Join(dir, "empty")
	if err := os.Mkdir(emptyRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	c.Path = "duplicity backup"
	c.Args = []string{emptyRepo, src, "1700000000", filepath.Join(dir, "backup-out")}
	c.Stdout = &bytes.Buffer{}
	if out := handle(t.Context(), c); len(out.Errors) > 0 {
		t.Fatalf("backup failed: %+v", out)
	}
	assertNoGroupOtherBits(t, filepath.Join(dir, "backup-out"))

	// Cleanup from a repository with 0644 files produces 0700/0600 output tree.
	c2, dir2 := fixture(t, `echo 'Duplicity backup complete.'`)
	if err := os.Chmod(filepath.Join(c2.Args[0], "duplicity-test"), 0o644); err != nil {
		t.Fatal(err)
	}
	c2.Path = "duplicity cleanup"
	c2.Args = []string{c2.Args[0], filepath.Join(dir2, "cleanup-out")}
	c2.Flags["force"] = "true"
	c2.Stdout = &bytes.Buffer{}
	if out := handle(t.Context(), c2); len(out.Errors) > 0 {
		t.Fatalf("cleanup failed: %+v", out)
	}
	assertNoGroupOtherBits(t, filepath.Join(dir2, "cleanup-out"))
}
