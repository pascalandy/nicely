package khard

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/khard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestManifestAudit(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if issues := contract.AuditManifest(m); len(issues) != 0 {
		t.Fatalf("unexpected manifest audit issues: %v", issues)
	}
}

func TestOutputExistsAndRace(t *testing.T) {
	for _, op := range []string{"move", "remove"} {
		t.Run(op, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := dir+"/source", dir+"/target"
			for _, d := range []string{src, dst, dir + "/existing-dir"} {
				if err := os.Mkdir(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(src+"/a.vcf", []byte(sample), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dir+"/existing-file", []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			makeArgs := func(out string) []string {
				if op == "move" {
					return []string{src, dst, "Alice", out}
				}
				return []string{src, "Alice", out}
			}
			c := testCall(t, dir)
			c.Path = "khard " + op
			c.Flags = map[string]string{"force": "true"}
			fake(t, "exit 9")
			want := contract.Verdict{Lead: client.CodeOutputExists, Exit: contract.ExitUsage}
			for _, occupied := range []string{dir + "/existing-file", dir + "/existing-dir"} {
				c.Args = makeArgs(occupied)
				providertest.Refuses(t, Provider, c, want, dir)
			}
			// Concurrent writer race at publish time (move returns EEXIST).
			raceOut := dir + "/raced"
			fake(t, `root=${2%/*}
case "$3" in
filename) echo "$root/source/a.vcf" ;;
move) /bin/mv "$root/source/a.vcf" "$root/target/test.vcf"; printf 'competitor' > '`+raceOut+`' ;;
remove) /bin/rm "$root/source/a.vcf"; printf 'competitor' > '`+raceOut+`' ;;
esac`)
			c.Args = makeArgs(raceOut)
			o := handle(t.Context(), c)
			assertFail(t, o, client.CodeOutputExists, contract.ExitUsage)
			if data, err := os.ReadFile(raceOut); err != nil || string(data) != "competitor" {
				t.Fatalf("competitor altered: %q %v", string(data), err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".khard-") {
					t.Fatalf("staging dir leaked: %s", e.Name())
				}
			}
		})
	}
}

func TestStderrOnExitZero(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	var out bytes.Buffer
	c.Stdout = &out

	// Benign warning on khard new with valid vCard succeeds with silent JSON stdout.
	fake(t, `root=${2%/*}
echo 'Wrapping unversioned vCard object, setting version to 3.0.' >&2
printf '%s' '`+sample+`' > "$root/target/new.vcf"`)
	o := handle(t.Context(), c)
	if len(o.Errors) != 0 || out.Len() != 0 {
		t.Fatalf("benign stderr failed: outcome=%+v stdout=%q", o, out.String())
	}
	if data, err := os.ReadFile(c.Args[1]); err != nil || string(data) != sample {
		t.Fatalf("unexpected vcard: %q %v", string(data), err)
	}

	// Exit 0 with stderr + truncated/empty output fails with RUNTIME (exit 1) and writes nothing.
	freshDir := t.TempDir()
	c = testCall(t, freshDir)
	for _, script := range []string{
		`echo 'warning on stderr' >&2; exit 0`,
		`root=${2%/*}; echo 'warning on stderr' >&2; printf 'BEGIN:VCARD\nVERSION:3.0\n' > "$root/target/new.vcf"`,
	} {
		fake(t, script)
		o = handle(t.Context(), c)
		assertFail(t, o, contract.Runtime, contract.ExitRuntime)
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatalf("expected no output file, got %v", err)
		}
	}
}

func TestStdoutModes(t *testing.T) {
	dir := t.TempDir()
	src := dir + "/source"
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	cardPath := src + "/a.vcf"
	if err := os.WriteFile(cardPath, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "for last do :; done\nprintf '%s' '"+sample+"' > \"$last\"")

	c := testCall(t, dir)
	c.Path = "khard export"
	c.Args = []string{cardPath, dir + "/out.vcf"}

	// JSON mode: 0 bytes on stdout for dry-run, success, and refusal.
	var buf bytes.Buffer
	c.JSON = true
	c.Stdout = &buf
	c.Flags = map[string]string{"dry-run": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 || buf.Len() != 0 {
		t.Fatalf("json dry-run: %+v %q", o, buf.String())
	}
	c.Flags = nil
	if o := handle(t.Context(), c); len(o.Errors) != 0 || buf.Len() != 0 {
		t.Fatalf("json run: %+v %q", o, buf.String())
	}
	// Refusal (occupied without --force) writes 0 bytes on stdout in both modes.
	o := handle(t.Context(), c)
	assertFail(t, o, contract.ConfirmationRequired, contract.ExitUsage)
	if buf.Len() != 0 {
		t.Fatalf("json refusal wrote stdout: %q", buf.String())
	}

	// Human mode: non-empty localized text on dry-run and success; 0 bytes on refusal.
	c.JSON = false
	buf.Reset()
	o = handle(t.Context(), c)
	assertFail(t, o, contract.ConfirmationRequired, contract.ExitUsage)
	if buf.Len() != 0 {
		t.Fatalf("human refusal wrote stdout: %q", buf.String())
	}
	c.Args = []string{cardPath, dir + "/human.vcf"}
	c.Flags = map[string]string{"dry-run": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 || !strings.Contains(buf.String(), "Would save") {
		t.Fatalf("human dry-run: %+v %q", o, buf.String())
	}
	buf.Reset()
	c.Flags = nil
	if o := handle(t.Context(), c); len(o.Errors) != 0 || !strings.Contains(buf.String(), "Saved") {
		t.Fatalf("human run: %+v %q", o, buf.String())
	}
	// Read command: JSON mode writes 0 bytes, human mode writes non-empty report.
	fake(t, "printf 'test\\tAlice\\tLocal\\n'")
	c.Path, c.Args = "khard list", []string{cardPath}
	c.JSON = true
	buf.Reset()
	if o := handle(t.Context(), c); len(o.Errors) != 0 || buf.Len() != 0 {
		t.Fatalf("json list: %+v %q", o, buf.String())
	}
	c.JSON = false
	buf.Reset()
	if o := handle(t.Context(), c); len(o.Errors) != 0 || !strings.Contains(buf.String(), "Alice") {
		t.Fatalf("human list: %+v %q", o, buf.String())
	}
}

func TestEnvIsolation(t *testing.T) {
	t.Setenv("KHARD_CONFIG", "/tmp/hostile-khard.conf")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/hostile-xdg")
	t.Setenv("EDITOR", "/tmp/hostile-editor")
	t.Setenv("MERGE_EDITOR", "/tmp/hostile-merge")
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("PYTHONUTF8", "0")

	fake(t, `for v in KHARD_CONFIG XDG_CONFIG_HOME EDITOR MERGE_EDITOR; do
  eval "set_val=\${$v+set}"
  if [ "$set_val" = set ]; then echo "leaked $v" >&2; exit 9; fi
done
if [ "$LC_ALL" != C ] || [ "$PYTHONUTF8" != 1 ]; then echo "bad locale" >&2; exit 9; fi
printf 'test\tAlice\tLocal\n'`)

	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path = "khard list"
	c.Args = c.Args[:1]
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatalf("env isolation failed: %+v", o)
	}
}

func assertFail(t *testing.T, o contract.Outcome, wantCode contract.Code, wantExit contract.ExitCode) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	if len(o.Errors) != 1 {
		t.Fatalf("expected 1 error (%s exit %d), got %+v", wantCode, wantExit, o)
	}
	e := o.Errors[0]
	exit, ok := reg.Exit(e.Code)
	if e.Code != wantCode || !ok || exit != wantExit {
		t.Fatalf("got code=%q exit=%d (registered=%v), want code=%q exit=%d", e.Code, exit, ok, wantCode, wantExit)
	}
	if e.Message == "" || e.Hint == "" {
		t.Fatalf("error %s missing message or hint: %+v", e.Code, e)
	}
}
