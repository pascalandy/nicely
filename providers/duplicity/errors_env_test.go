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
