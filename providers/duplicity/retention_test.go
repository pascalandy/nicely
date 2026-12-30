package duplicity

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func retentionArgs(verb, repo, out string) []string {
	if verb == "cleanup" {
		return []string{repo, out}
	}
	return []string{repo, "1", out}
}

func TestRetentionOverwriteAndConfirmation(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	for _, verb := range []string{"cleanup", "prune", "trim", "expire"} {
		t.Run(verb, func(t *testing.T) {
			c, dir := fixture(t, "echo 'Duplicity backup complete.'")
			repo := c.Args[0]
			c.Path = "duplicity " + verb
			c.Args = retentionArgs(verb, repo, filepath.Join(dir, "absent"))

			// Non-interactive without --force refuses on absent destination.
			out := handle(t.Context(), c)
			v := reg.Decide(out)
			if v.Lead != contract.ConfirmationRequired || v.Exit != 2 {
				t.Fatalf("absent refuse: got %+v", v)
			}
			// Dry-run succeeds on absent destination without creating it.
			c.Flags["dry-run"] = "true"
			var dryBuf bytes.Buffer
			c.Stdout = &dryBuf
			if out = handle(t.Context(), c); len(out.Errors) > 0 || dryBuf.Len() == 0 {
				t.Fatalf("absent dry-run failed: %+v", out)
			}
			if _, err := os.Stat(filepath.Join(dir, "absent")); !os.IsNotExist(err) {
				t.Fatal(err)
			}
			delete(c.Flags, "dry-run")

			// Occupied destination directory: refuse without --force and preserve sentinel.
			occupied := filepath.Join(dir, "kept")
			if err := os.Mkdir(occupied, 0o700); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(occupied, "sentinel")
			if err := os.WriteFile(sentinel, []byte("keep-me"), 0o600); err != nil {
				t.Fatal(err)
			}
			c.Args = retentionArgs(verb, repo, occupied)
			c.Stdout = &bytes.Buffer{}
			out = handle(t.Context(), c)
			v = reg.Decide(out)
			if v.Lead != contract.ConfirmationRequired || v.Exit != 2 {
				t.Fatalf("occupied refuse: got %+v", v)
			}
			if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep-me" {
				t.Fatalf("sentinel modified on refusal: %q %v", data, err)
			}

			// Dry-run on occupied directory succeeds without modifying sentinel.
			c.Flags["dry-run"] = "true"
			dryBuf.Reset()
			c.Stdout = &dryBuf
			if out = handle(t.Context(), c); len(out.Errors) > 0 || dryBuf.Len() == 0 {
				t.Fatalf("occupied dry-run failed: %+v", out)
			}
			if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep-me" {
				t.Fatalf("sentinel modified on dry-run: %q %v", data, err)
			}
			delete(c.Flags, "dry-run")

			// Interactive decline leaves occupied directory untouched.
			c.Mode = contract.Interactive
			c.Stdin = strings.NewReader("n\n")
			c.Stdout = &bytes.Buffer{}
			out = handle(t.Context(), c)
			v = reg.Decide(out)
			if v.Lead != contract.ConfirmationRequired || v.Exit != 2 {
				t.Fatalf("interactive decline: got %+v", v)
			}
			if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep-me" {
				t.Fatalf("sentinel modified on decline: %q %v", data, err)
			}

			// Interactive accept replaces occupied directory.
			c.Stdin = strings.NewReader("y\n")
			c.Stdout = &bytes.Buffer{}
			if out = handle(t.Context(), c); len(out.Errors) > 0 {
				t.Fatalf("interactive accept failed: %+v", out)
			}
			if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
				t.Fatalf("expected sentinel replaced, stat err=%v", err)
			}
			if _, err := os.Stat(filepath.Join(occupied, "duplicity-test")); err != nil {
				t.Fatalf("expected copied repo entry in replaced dir: %v", err)
			}

			// Non-interactive --force replaces occupied directory again.
			if err := os.WriteFile(sentinel, []byte("old-again"), 0o600); err != nil {
				t.Fatal(err)
			}
			c.Mode = contract.NonInteractive
			c.Stdin = nil
			c.Flags["force"] = "true"
			var forceBuf bytes.Buffer
			c.Stdout = &forceBuf
			if out = handle(t.Context(), c); len(out.Errors) > 0 || forceBuf.Len() == 0 {
				t.Fatalf("force replace failed: %+v stdout=%q", out, forceBuf.String())
			}
			if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
				t.Fatalf("expected sentinel replaced with --force, stat err=%v", err)
			}
		})
	}
}

func TestRetentionNonDirAndOverlapRefusedEvenWithForce(t *testing.T) {
	c, dir := fixture(t, "echo 'Duplicity backup complete.'")
	repo := c.Args[0]
	plain := filepath.Join(dir, "plain-file")
	if err := os.WriteFile(plain, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "real-dir")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "dir-link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	c.Path = "duplicity cleanup"
	c.Flags["force"] = "true"
	for _, bad := range []string{plain, link} {
		c.Args = []string{repo, bad}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_OCCUPIED", Exit: 2}, dir)
	}
	// Repository itself or ancestor enclosing repository is invalid even with --force.
	for _, overlap := range []string{repo, dir, filepath.Join(repo, "sub")} {
		c.Args = []string{repo, overlap}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DUPLICITY_INVALID", Exit: 2}, dir)
	}
}

func TestRetentionForceFailureAndConcurrentChangePreserveOutput(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()

	// Duplicity failure leaves existing occupied directory intact.
	c, dir := fixture(t, "echo 'boom' >&2; exit 1")
	occupied := filepath.Join(dir, "kept")
	if err := os.Mkdir(occupied, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(occupied, "sentinel")
	if err := os.WriteFile(sentinel, []byte("intact"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "duplicity cleanup"
	c.Args = []string{c.Args[0], occupied}
	c.Flags["force"] = "true"
	c.Stdout = &bytes.Buffer{}
	out := handle(t.Context(), c)
	v := reg.Decide(out)
	if v.Lead != contract.Runtime || v.Exit != 1 {
		t.Fatalf("expected RUNTIME/1 on failure, got %+v", v)
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "intact" {
		t.Fatalf("sentinel lost on failure: %q %v", data, err)
	}

	// Concurrent modification to occupied output during duplicity execution triggers DUPLICITY_OCCUPIED without replacing.
	raceDir := t.TempDir()
	raceOut := filepath.Join(raceDir, "kept")
	if err := os.Mkdir(raceOut, 0o700); err != nil {
		t.Fatal(err)
	}
	raceSentinel := filepath.Join(raceOut, "sentinel")
	if err := os.WriteFile(raceSentinel, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	c2, _ := fixture(t, `printf concurrent > "`+filepath.Join(raceOut, "added")+`"
echo 'Duplicity backup complete.'`)
	c2.Path = "duplicity cleanup"
	c2.Args = []string{c2.Args[0], raceOut}
	c2.Flags["force"] = "true"
	c2.Stdout = &bytes.Buffer{}
	out2 := handle(t.Context(), c2)
	v2 := reg.Decide(out2)
	if v2.Lead != "DUPLICITY_OCCUPIED" || v2.Exit != 2 {
		t.Fatalf("expected DUPLICITY_OCCUPIED/2 on concurrent change, got %+v", v2)
	}
	if data, err := os.ReadFile(filepath.Join(raceOut, "added")); err != nil || string(data) != "concurrent" {
		t.Fatalf("concurrent update must be preserved, got %q %v", data, err)
	}
}
