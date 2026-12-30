package duplicity

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestStderrAndExitHygiene(t *testing.T) {
	cases := []struct {
		name     string
		script   string
		wantCode contract.Code
		wantExit contract.ExitCode
	}{
		{"missing-path-exit19", "echo 'nope not found in archive - no files restored.' >&2; echo 'Duplicity backup complete.'; exit 19", "DUPLICITY_INVALID", 2},
		{"missing-path-exit0", "echo 'nope not found in archive - no files restored.' >&2; echo 'Duplicity backup complete.'; exit 0", "DUPLICITY_INVALID", 2},
		{"corrupt-exit21", "echo 'Invalid data - SHA1 hash mismatch' >&2; exit 21", contract.Runtime, 1},
		{"truncated-exit0", "echo truncated", contract.Runtime, 1},
		{"unmatched-exit1", "echo unknown >&2; exit 1", contract.Runtime, 1},
		{"stderr-on-exit0", "for last in \"$@\"; do :; done; printf x > \"$last/item\"; echo 'unexpected warning' >&2; echo 'Duplicity backup complete.'; exit 0", contract.Runtime, 1},
		{"stderr-newline-only-exit0", "for last in \"$@\"; do :; done; printf x > \"$last/item\"; printf '\\n' >&2; echo 'Duplicity backup complete.'; exit 0", contract.Runtime, 1},
		{"stderr-whitespace-only-exit0", "for last in \"$@\"; do :; done; printf x > \"$last/item\"; printf '   \\t\\n' >&2; echo 'Duplicity backup complete.'; exit 0", contract.Runtime, 1},
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, jsonMode := range []bool{false, true} {
				c, _ := fixture(t, tc.script)
				var buf bytes.Buffer
				c.Stdout = &buf
				c.JSON = jsonMode
				out := handle(t.Context(), c)
				v := reg.Decide(out)
				if v.Lead != tc.wantCode || v.Exit != tc.wantExit {
					t.Fatalf("json=%v got %+v want %s/%d", jsonMode, v, tc.wantCode, tc.wantExit)
				}
				if buf.Len() != 0 {
					t.Fatalf("json=%v expected silent stdout on error, got %q", jsonMode, buf.String())
				}
				if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
					t.Fatalf("output must not be published on error: %v", err)
				}
			}
		})
	}
}

func TestEnvIsolation(t *testing.T) {
	t.Setenv("PASSPHRASE", "secret-pass")
	t.Setenv("SIGN_PASSPHRASE", "secret-sign")
	t.Setenv("BACKEND_PASSWORD", "secret-backend")
	t.Setenv("FTP_PASSWORD", "secret-ftp")
	t.Setenv("PYDEVD", "vscode")
	capture := filepath.Join(t.TempDir(), "env.txt")
	c, _ := fixture(t, `/usr/bin/env > "`+capture+`"
echo 'Number of contained backup sets: 1'
echo 'Duplicity backup complete.'`)
	c.Path = "duplicity status"
	c.Args = []string{c.Args[0]}
	var buf bytes.Buffer
	c.Stdout = &buf
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 {
		t.Fatal(out)
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			got[k] = v
		}
	}
	for _, stripped := range []string{"PASSPHRASE", "SIGN_PASSPHRASE", "BACKEND_PASSWORD", "FTP_PASSWORD", "PYDEVD"} {
		if _, present := got[stripped]; present {
			t.Fatalf("env var %s should be stripped, got %q", stripped, got[stripped])
		}
	}
	if got["LC_ALL"] != "C" || got["TZ"] != "UTC0" {
		t.Fatalf("expected LC_ALL=C TZ=UTC0, got LC_ALL=%q TZ=%q", got["LC_ALL"], got["TZ"])
	}
	home := got["HOME"]
	if home == "" || got["TMPDIR"] != home || got["TEMP"] != home || got["TMP"] != home {
		t.Fatalf("expected private HOME/TMPDIR/TEMP/TMP, got %v", got)
	}
	for _, key := range []string{"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "GNUPGHOME"} {
		if !strings.HasPrefix(got[key], home+"/") {
			t.Fatalf("expected %s inside %s, got %q", key, home, got[key])
		}
	}
}

func TestCheckContentsRefusesWhitespaceStderr(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	for _, tc := range []struct {
		name   string
		stderr string
	}{
		{"newline-only", `\n`},
		{"spaces-tabs-newline", `   \t\n`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, dir := fixture(t, `for last in "$@"; do :; done
if [ "$1" = restore ]; then
 /bin/mkdir -p "$last"
 printf payload > "$last/item"
 printf '`+tc.stderr+`' >&2
 echo 'Duplicity backup complete.'
 exit 0
fi
out="${last#file://}"
printf manifest > "$out/duplicity-full.20231114T221320Z.manifest"
printf 'SourceFiles 1\nErrors 0\nDuplicity backup complete.\n'`)
			src := filepath.Join(dir, "src")
			if err := os.Mkdir(src, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "item"), []byte("payload"), 0o600); err != nil {
				t.Fatal(err)
			}
			emptyRepo := filepath.Join(dir, "empty")
			if err := os.Mkdir(emptyRepo, 0o700); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(dir, "out")
			c.Path = "duplicity backup"
			c.Args = []string{emptyRepo, src, "1700000000", dst}
			var buf bytes.Buffer
			c.Stdout = &buf
			out := handle(t.Context(), c)
			v := reg.Decide(out)
			if v.Lead != contract.Runtime || v.Exit != 1 {
				t.Fatalf("expected RUNTIME/1 on checkContents whitespace stderr, got %+v", v)
			}
			if buf.Len() != 0 {
				t.Fatalf("expected silent stdout on error, got %q", buf.String())
			}
			if _, err := os.Stat(dst); !os.IsNotExist(err) {
				t.Fatalf("output must not be published on checkContents error: %v", err)
			}
		})
	}
}

func TestListParsingRejectsAmbiguousAndCorruptedOutput(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	cases := []struct {
		name   string
		stdout string
	}{
		{
			name:   "newline-continuation-with-dup",
			stdout: "Last full backup date: Tue Nov 14 22:13:20 2023\nTue Nov 14 22:13:20 2023 .\nTue Nov 14 22:13:20 2023 a\nTue Nov 14 22:13:20 2023 a\nb\nDuplicity backup complete.\n",
		},
		{
			name:   "newline-continuation-only",
			stdout: "Last full backup date: Tue Nov 14 22:13:20 2023\nTue Nov 14 22:13:20 2023 .\nTue Nov 14 22:13:20 2023 a\nb\nDuplicity backup complete.\n",
		},
		{
			name:   "trailing-newline-filename",
			stdout: "Last full backup date: Tue Nov 14 22:13:20 2023\nTue Nov 14 22:13:20 2023 .\nTue Nov 14 22:13:20 2023 a\n\nDuplicity backup complete.\n",
		},
		{
			name:   "malformed-after-entries",
			stdout: "Last full backup date: Tue Nov 14 22:13:20 2023\nTue Nov 14 22:13:20 2023 .\ncorrupted record\nDuplicity backup complete.\n",
		},
		{
			name:   "unexpected-preamble",
			stdout: "Unexpected warning on stdout\nTue Nov 14 22:13:20 2023 .\nDuplicity backup complete.\n",
		},
		{
			name:   "duplicate-path",
			stdout: "Last full backup date: Tue Nov 14 22:13:20 2023\nTue Nov 14 22:13:20 2023 .\nTue Nov 14 22:13:20 2023 item\nTue Nov 14 22:13:20 2023 item\nDuplicity backup complete.\n",
		},
		{
			name:   "empty-listing",
			stdout: "Local and Remote metadata are synchronized, no sync needed.\nLast full backup date: none\nDuplicity backup complete.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := filepath.Join(t.TempDir(), "stdout.txt")
			if err := os.WriteFile(payload, []byte(tc.stdout), 0o600); err != nil {
				t.Fatal(err)
			}
			c, _ := fixture(t, `/bin/cat "`+payload+`"`)
			c.Path = "duplicity list"
			c.Args = []string{c.Args[0]}
			var buf bytes.Buffer
			c.Stdout = &buf
			out := handle(t.Context(), c)
			v := reg.Decide(out)
			if v.Lead != contract.Runtime || v.Exit != 1 {
				t.Fatalf("expected RUNTIME/1, got %+v (data=%+v)", v, out.Data)
			}
			if buf.Len() != 0 {
				t.Fatalf("expected silent stdout on error, got %q", buf.String())
			}
		})
	}
}
