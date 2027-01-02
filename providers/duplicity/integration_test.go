package duplicity

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/duplicity/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRetentionFromSymlinkedWorkingDirectory(t *testing.T) {
	c, dir := fixture(t, "exit 1")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PWD", alias)
	c.Path = "duplicity prune"
	c.Flags["force"] = "true"
	for _, args := range [][]string{{c.Args[0], "1", "-repo"}, {"-repo", "1", c.Args[0]}} {
		c.Args = args
		if _, err := client.Prepare(c); !errors.Is(err, client.ErrInvalid) {
			t.Errorf("accepted overlapping paths %q: %v", args, err)
		}
	}
}

func TestRetentionFalseDoesNotAuthorize(t *testing.T) {
	for _, verb := range []string{"cleanup", "prune", "trim", "expire"} {
		t.Run(verb, func(t *testing.T) {
			c, dir := fixture(t, "exit 1")
			c.Path = "duplicity " + verb
			c.Flags["force"] = "false"
			c.Flags["dry-run"] = "false"
			c.Args = retentionArgs(verb, c.Args[0], filepath.Join(dir, "out"))
			out := handle(t.Context(), c)
			if len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
				t.Fatalf("expected confirmation refusal: %+v", out)
			}
			if _, err := os.Lstat(c.Args[len(c.Args)-1]); !os.IsNotExist(err) {
				t.Fatalf("unexpected output: %v", err)
			}
		})
	}
}

func TestRecoveryReportsCompletePath(t *testing.T) {
	c, dir := fixture(t, "exit 1")
	parked := filepath.Join(dir, strings.Repeat("long path ", 12), ".ncly-duplicity-123", "old")
	out := failure(c, &client.RecoveryError{Backup: parked})
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, parked) || !strings.Contains(out.Errors[0].Hint, parked) {
		t.Fatalf("incomplete recovery path: %+v", out.Errors)
	}
}

func TestListContinuationLooksLikeEntry(t *testing.T) {
	c, _ := fixture(t, `while [ "$#" -gt 0 ]; do
 if [ "$1" = --log-file ]; then
  printf "%s\n" "INFO 10 20231114T221320Z '.' dir" "INFO 10 20231114T221320Z 'a\\nTue Nov 14 22:13:20 2023 b' reg" > "$2"
 fi
 shift
done
printf 'Tue Nov 14 22:13:20 2023 .\nTue Nov 14 22:13:20 2023 a\nTue Nov 14 22:13:20 2023 b\nDuplicity backup complete.\n'`)
	c.Path = "duplicity list"
	c.Args = c.Args[:1]
	out := handle(t.Context(), c)
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatalf("expected ambiguous listing refusal: %+v", out)
	}
}

func TestRetentionPromptNamesFolderAndOperation(t *testing.T) {
	for _, verb := range []string{"cleanup", "prune", "trim", "expire"} {
		t.Run(verb, func(t *testing.T) {
			c, dir := fixture(t, "exit 1")
			c.Path = "duplicity " + verb
			c.Mode = contract.Interactive
			repo := c.Args[0]
			prefix := filepath.Join(dir, strings.Repeat("x", 90)+`"\`)
			for _, suffix := range []string{"new", "A", "B"} {
				dst := prefix + suffix
				sentinel := filepath.Join(dst, "sentinel")
				want := "Create a new folder"
				if suffix != "new" {
					want = "Replace the entire folder"
					if err := os.Mkdir(dst, 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(sentinel, []byte("original"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				c.Args = retentionArgs(verb, repo, dst)
				var prompt bytes.Buffer
				c.Stdout = &prompt
				c.Stdin = strings.NewReader("n\n")
				out := handle(t.Context(), c)
				if len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
					t.Fatalf("decline: %+v", out)
				}
				physical, err := filepath.EvalSymlinks(dir)
				if err != nil {
					t.Fatal(err)
				}
				quoted := strconv.QuoteToGraphic(filepath.Join(physical, filepath.Base(dst)))
				if !strings.Contains(prompt.String(), want) || !strings.Contains(prompt.String(), quoted) {
					t.Errorf("missing action or full escaped destination in %q", prompt.String())
				}
				if suffix == "new" {
					if _, err := os.Lstat(dst); !os.IsNotExist(err) {
						t.Fatal("decline created a destination")
					}
				} else if b, err := os.ReadFile(sentinel); err != nil || string(b) != "original" {
					t.Fatalf("decline changed sentinel: %q %v", b, err)
				}
			}
		})
	}
}

func TestCleanupWarningAfterSuccessfulReplacement(t *testing.T) {
	c, dir := fixture(t, "echo 'Duplicity backup complete.'")
	c.Path = "duplicity cleanup"
	c.Flags["force"] = "true"
	dst := c.Args[1]
	locked := filepath.Join(dst, "locked")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "old"), []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(locked, 0o700)
		for _, path := range parkedPaths(t, dir) {
			_ = os.Chmod(filepath.Join(path, "old", "locked"), 0o700)
		}
	})
	out := handle(t.Context(), c)
	if len(out.Errors) != 0 || out.Data.(fields)["output"] != dst {
		t.Fatalf("replacement failed: %+v", out)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "duplicity-test")); err != nil || string(data) != "fixture" {
		t.Fatalf("published data: %q %v", data, err)
	}
	left := parkedPaths(t, dir)
	if len(left) == 0 && os.Geteuid() == 0 {
		return
	}
	if len(left) != 1 || len(out.Warnings) != 1 || out.Warnings[0].Code != "DUPLICITY_CLEANUP_FAILED" ||
		!strings.Contains(out.Warnings[0].Message, left[0]) || out.Effect != contract.NonRepeatableEffect {
		t.Fatalf("published but cleanup status or path missing: %+v, leftovers %v", out, left)
	}
}

func parkedPaths(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, ".ncly-duplicity-*"))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestNoRecoveryPathWithoutIdentity(t *testing.T) {
	c, _ := fixture(t, "exit 1")
	out := failure(c, &client.RecoveryError{Err: os.ErrExist})
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime ||
		!strings.Contains(out.Errors[0].Message, "could not be verified") || strings.Contains(out.Errors[0].Hint, "move it back") {
		t.Fatalf("unverified backup advertised: %+v", out)
	}
}
