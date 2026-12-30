package duplicity

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	existing := filepath.Join(dir, "existing")
	if err := os.Mkdir(existing, 0o700); err != nil {
		t.Fatal(err)
	}
	c.Args[1] = existing
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_OCCUPIED", Exit: 2}, dir)
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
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

func TestHumanOutputAndDryRun(t *testing.T) {
	c, _ := fixture(t, `if [ "$1" = restore ]; then
 for last in "$@"; do :; done
 /bin/mkdir "$last"
 printf fixture > "$last/duplicity-test"
fi
echo 'Verify complete: 2 file(s) compared, 0 difference(s) found.'
echo 'Duplicity backup complete.'`)
	c.Flags["dry-run"] = "true"
	var dryBuf bytes.Buffer
	c.Stdout = &dryBuf
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 || dryBuf.Len() == 0 || strings.HasPrefix(strings.TrimSpace(dryBuf.String()), "{") {
		t.Fatalf("expected plain human dry-run stdout, got out=%+v stdout=%q", out, dryBuf.String())
	}
	delete(c.Flags, "dry-run")
	c.Path = "duplicity verify"
	c.Args[1] = c.Args[0]
	var buf bytes.Buffer
	c.Stdout = &buf
	out = handle(t.Context(), c)
	if len(out.Errors) > 0 || out.Data.(fields)["count"] != 2 || buf.Len() == 0 || strings.HasPrefix(strings.TrimSpace(buf.String()), "{") {
		t.Fatalf("expected plain human success stdout, got out=%+v stdout=%q", out, buf.String())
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

func TestProtectInputsAndAdversarialPaths(t *testing.T) {
	c, dir := fixture(t, "exit 1")
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(c.Args[0], alias); err != nil {
		t.Fatal(err)
	}
	// Invalid output shapes: inside repo, missing parent + .., symlink + .., ancestor containing repo, dot/dotdot/dash/root.
	for _, s := range []string{
		c.Args[0],
		alias + "/new",
		dir + "/missing/../out",
		alias + "/../-repo/new",
		alias + "/..",
		dir,
		".",
		"..",
		"-",
		"/",
	} {
		c.Args[1] = s
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
	}
	// Output equal to, inside, or enclosing source on backup must fail DUPLICITY_INVALID.
	srcParent := filepath.Join(dir, "srcparent")
	src := filepath.Join(srcParent, "src")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	backupCall := c
	backupCall.Path = "duplicity backup"
	for _, out := range []string{src, filepath.Join(src, "nested"), srcParent} {
		backupCall.Args = []string{c.Args[0], src, "1700000000", out}
		providertest.Refuses(t, Provider, backupCall, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
	}
	// Existing regular file or symlink at output must fail DUPLICITY_OCCUPIED.
	plainFile := filepath.Join(dir, "plain")
	if err := os.WriteFile(plainFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, occupied := range []string{plainFile, alias} {
		c.Args[1] = occupied
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_OCCUPIED", Exit: 2}, dir)
	}
	// Leading-dash output name is accepted safely.
	dashCall, dashDir := fixture(t, `for last in "$@"; do :; done
printf ok > "$last/item"
echo 'Duplicity backup complete.'`)
	dashCall.Args[1] = filepath.Join(dashDir, "-out")
	dashCall.Stdout = &bytes.Buffer{}
	if out := handle(t.Context(), dashCall); len(out.Errors) > 0 {
		t.Fatalf("leading-dash output should succeed: %+v", out)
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
