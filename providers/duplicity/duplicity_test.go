package duplicity

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, script string) (provider.Call, string) {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	fake := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'duplicity 3.2.2'; exit 0; fi\n" + script
	if err = os.WriteFile(filepath.Join(bin, "duplicity"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(bin, "gpg"), []byte("#!/bin/sh\necho 'gpg (GnuPG) 2.4.9'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	repo := filepath.Join(dir, "-repo")
	if err = os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(repo, "duplicity-test"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "duplicity restore", Args: []string{repo, filepath.Join(dir, "new")}, Printer: b.Printer("en"), Flags: map[string]string{}}, dir
}

func TestRefusals(t *testing.T) {
	c, dir := fixture(t, "exit 1")
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_OCCUPIED", Exit: 2}, dir)
	c.Args[1] = filepath.Join(dir, "new")
	c.Flags["path"] = "../escape"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
	delete(c.Flags, "path")
	for _, other := range []string{"duplicity", "gpg"} {
		original := os.Getenv("PATH")
		only := t.TempDir()
		if err := os.Symlink(filepath.Join(original, other), filepath.Join(only, other)); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", only)
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
		t.Setenv("PATH", original)
	}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestFailure(t *testing.T) {
	for _, script := range []string{"echo truncated", "echo unknown >&2; exit 1"} {
		c, _ := fixture(t, script)
		out := handle(t.Context(), c)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatal(out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestReport(t *testing.T) {
	c, _ := fixture(t, `if [ "$1" = restore ]; then
 for last in "$@"; do :; done
 /bin/mkdir "$last"
 printf fixture > "$last/duplicity-test"
fi
echo 'Verify complete: 2 file(s) compared, 0 difference(s) found.'
echo 'Duplicity backup complete.'`)
	c.Path = "duplicity verify"
	c.Args[1] = c.Args[0]
	var buf bytes.Buffer
	c.Stdout = &buf
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 || out.Data.(fields)["count"] != 2 || buf.Len() == 0 {
		t.Fatal(out)
	}
}

func TestCancellation(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		c, _ := fixture(t, `: >"`+marker+`"; exec /bin/sleep 10`)
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{c.Args[0]}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestProtectInputs(t *testing.T) {
	c, dir := fixture(t, "exit 1")
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(c.Args[0], alias); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{alias + "/new", dir + "/missing/../out", alias + "/../-repo/new"} {
		c.Args[1] = s
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
	}
}

func TestRetention(t *testing.T) {
	for _, verb := range []string{"prune", "trim", "expire", "cleanup"} {
		c, dir := fixture(t, "exit 1")
		c.Path = "duplicity " + verb
		if verb != "cleanup" {
			c.Args = []string{c.Args[0], "1", c.Args[1]}
		}
		out := handle(t.Context(), c)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
			t.Fatal(out)
		}
		c.Flags["dry-run"] = "true"
		if out = handle(t.Context(), c); len(out.Errors) > 0 {
			t.Fatal(out)
		}
		if _, err := os.Stat(filepath.Join(dir, "new")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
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
		if err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err == nil && info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s: %o", name, info.Mode().Perm())
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidRepositoryAndDates(t *testing.T) {
	c, dir := fixture(t, "exit 1")
	repo, dst := c.Args[0], c.Args[1]
	refuse := func(verb string, args ...string) {
		t.Helper()
		c.Path = "duplicity " + verb
		c.Args = args
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
	}
	refuse("restore", "file://"+repo, dst)
	for _, name := range []string{"empty", "other", "duplicity-key.gpg", "duplicity-link"} {
		bad := t.TempDir()
		file := filepath.Join(bad, name)
		var err error
		switch name {
		case "empty":
		case "duplicity-link":
			err = os.Symlink(filepath.Join(repo, "duplicity-test"), file)
		default:
			err = os.WriteFile(file, []byte("test"), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
		refuse("restore", bad, dst)
	}
	if err := os.WriteFile(filepath.Join(repo, "duplicity-full.20231114T221320Z.manifest"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, epoch := range []string{"0", "1699999999", "1700000000"} {
		refuse("backup", repo, repo, epoch, dst)
	}
	for _, op := range []string{"expire", "trim", "prune"} {
		refuse(op, repo, "0", dst)
	}
	c.Flags["time"] = "0"
	refuse("restore", repo, dst)
}
