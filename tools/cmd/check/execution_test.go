package main

import (
	"strings"
	"testing"
)

func TestAffectedFailureActuallyExecutes(t *testing.T) {
	root := fixture(t)
	put(t, root, "providers/leaf/leaf_test.go", `package leaf
import "testing"
func TestAffectedDefect(t *testing.T) {
    if Value != 1 { t.Fatal("affected defect reached") }
}
`)
	if r := invoke(t, root, "--phase", "test"); r.err != nil {
		t.Fatalf("valid affected test failed: %s\n%s", r.out, r.stderr)
	}
	put(t, root, "providers/leaf/leaf.go", "package leaf\nconst Value = 2\n")
	r := invoke(t, root, "--phase", "test")
	if r.err == nil || !strings.Contains(r.out, "affected defect reached") {
		t.Fatalf("affected defect escaped execution: %+v", r)
	}
	if !strings.Contains(r.stderr, "phase=test") {
		t.Fatalf("missing executed-phase record: %s", r.stderr)
	}
}

func TestBaseOverrideAndHeadGuard(t *testing.T) {
	root := fixture(t)
	put(t, root, "infrastructure.yml", "changed: true\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "infrastructure")
	put(t, root, "providers/leaf/leaf.go", "package leaf\nconst Value = 2\n")
	if p := planned(t, root); p.Tier != "full" {
		t.Fatalf("real branch base lost infrastructure change: %+v", p)
	}
	if p := planned(t, root, "--base", "HEAD"); p.Tier != "affected" {
		t.Fatalf("explicit future-leaf base ignored: %+v", p)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--base", "missing-base"}, "resolve base"},
		{[]string{"--head", testGit(t, root, "rev-parse", "base")}, "HEAD differs"},
	} {
		if r := invoke(t, root, append([]string{"--plan"}, tc.args...)...); r.err == nil || !strings.Contains(r.stderr, tc.want) {
			t.Fatalf("invalid base or stale SHA accepted, or failed for another reason: %+v", r)
		}
	}
}

func TestMetadataDiscoveryFailureCannotPass(t *testing.T) {
	root := fixture(t)
	put(t, root, "providers/leaf/broken.go", "this is not Go\n")
	r := invoke(t, root, "--plan")
	if r.err == nil || !strings.Contains(r.stderr, "go discovery") {
		t.Fatalf("failed package discovery produced a plan: %+v", r)
	}
}

func TestRuntimeScenarioOwnershipChoosesFull(t *testing.T) {
	root := fixture(t)
	put(t, root, "providers/leaf/testdata/script/check.txtar", "exec leaf\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "scenario")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "providers/leaf/leaf.go", "package leaf\nconst Value = 2\n")
	if p := planned(t, root); p.Tier != "full" || !strings.Contains(strings.Join(p.Reasons, " "), "scenarios") {
		t.Fatalf("dynamic host consumer escaped: %+v", p)
	}
}
