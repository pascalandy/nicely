package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveProviderInputsRerun(t *testing.T) {
	for _, dir := range []string{"providers/leaf", "providers/leaf/client"} {
		t.Run(dir, func(t *testing.T) {
			root := fixture(t)
			pkg := filepath.Base(dir)
			put(t, root, dir+"/input.go", "package "+pkg+"\nvar Input = 1\n")
			put(t, root, dir+"/input_test.go", "package "+pkg+`
import ("os"; "os/exec"; "path/filepath"; "testing")
func TestInstalledProgram(t *testing.T) {
    data, err := exec.Command(filepath.Join(os.Getenv("NCLY_TEST_TARGET"), "program")).CombinedOutput()
    if err != nil || string(data) != "valid\n" { t.Fatal("installed program change reached", string(data), err) }
}
`)
			testGit(t, root, "add", ".")
			testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "live consumer")
			testGit(t, root, "tag", "-f", "base")
			put(t, root, dir+"/input.go", "package "+pkg+"\nvar Input = 2\n")
			bin := t.TempDir()
			put(t, bin, "program", "#!/bin/sh\nprintf 'valid\\n'\n")
			if err := os.Chmod(filepath.Join(bin, "program"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("NCLY_TEST_TARGET", bin)
			if r := invoke(t, root, "--phase", "test"); r.err != nil {
				t.Fatalf("warming live consumer failed: %+v", r)
			}
			put(t, bin, "program", "#!/bin/sh\nprintf 'broken\\n'\n")
			r := invoke(t, root, "--phase", "test")
			if r.err == nil || !strings.Contains(r.out, "installed program change reached") {
				t.Fatalf("installed program change was cached or omitted: %+v", r)
			}
			if strings.Contains(r.out, "(cached)") {
				t.Fatalf("live test did not execute: %+v", r)
			}
		})
	}
}
