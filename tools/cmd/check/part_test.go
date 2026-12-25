package main

import (
	"os/exec"
	"strings"
	"testing"
)

// Each job of CI runs one part of the exhaustive tier. The security scan belongs to the part code
// alone, so the jobs together scan once, and a secret still fails.
func TestPartScansOnceAndReachesTheScript(t *testing.T) {
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for full dispatch")
	}
	root := fixture(t)
	put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
	put(t, root, "justfile", "gitleaks-staged:\n    gitleaks git --staged --no-banner --redact --log-level warn\n")
	put(t, root, "scripts/check.sh", "#!/usr/bin/env bash\necho \"check.sh ${*:3}\"\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "executor fixture")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "changed.txt", "CHECKER_SECRET_SENTINEL_0123456789\n")
	for _, tc := range []struct {
		part string
		scan bool
	}{{"", true}, {"code", true}, {"race", false}} {
		args := []string{"--full", "--keep-going"}
		want := "check.sh --keep-going"
		if tc.part != "" {
			args = append(args, "--part", tc.part)
			want += " --part " + tc.part
		}
		r := invoke(t, root, args...)
		if !strings.Contains(r.out, want+"\n") {
			t.Errorf("part %q: check.sh got other arguments: %+v", tc.part, r)
		}
		if scanned := strings.Contains(r.stderr, "phase=security"); scanned != tc.scan || (r.err != nil) != tc.scan {
			t.Errorf("part %q: scanned %t, failed %t, want both %t: %+v", tc.part, scanned, r.err != nil, tc.scan, r)
		}
	}
}
