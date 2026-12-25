package main

import (
	"os/exec"
	"slices"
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

func TestRuntimeScenarioOwnershipChoosesBroadGo(t *testing.T) {
	root := fixture(t)
	put(t, root, "providers/leaf/testdata/script/check.txtar", "exec leaf\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "scenario")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "providers/leaf/leaf.go", "package leaf\nconst Value = 2\n")
	if p := planned(t, root); p.Tier != "affected" || !p.Integration || !strings.Contains(strings.Join(p.Reasons, " "), "scenarios") {
		t.Fatalf("dynamic host consumer escaped: %+v", p)
	} else if !slices.ContainsFunc(p.Targets, func(target target) bool {
		return target.Dir == "cmd/ncly" && target.Fresh && !target.TestsOnly
	}) {
		t.Fatalf("scenario host was not selected uncached: %+v", p)
	}
}

func TestMixedDocumentationFailureActuallyExecutes(t *testing.T) {
	root := fixture(t)
	put(t, root, "tools/cmd/plan/input_test.go", `package main
import ("os"; "strings"; "testing")
func TestDocumentationInput(t *testing.T) {
    data, err := os.ReadFile("../../../README.md")
    if err != nil || !strings.HasPrefix(string(data), "valid") { t.Fatal("documentation assertion reached", err) }
}
`)
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "doc consumer")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "providers/qpdf/warnings.go", "package qpdf\nconst Value = 2\n")
	put(t, root, "README.md", "valid update\n")
	if r := invoke(t, root, "--phase", "test"); r.err != nil {
		t.Fatalf("valid mixed input failed: %+v", r)
	}
	put(t, root, "README.md", "broken\n")
	if r := invoke(t, root, "--phase", "test"); r.err == nil || !strings.Contains(r.out, "documentation assertion reached") {
		t.Fatalf("mixed docs assertion escaped execution: %+v", r)
	}
}

func TestDocOnlyDispatchSkipsCodePhases(t *testing.T) {
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for all-phase dispatch")
	}
	root := fixture(t)
	put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
	put(t, root, "justfile", "[positional-arguments]\nlimits *args:\n    @echo limits executed\n")
	put(t, root, "internal/cli/assert_test.go", `package cli
import ("os"; "testing")
func TestAssertionOwner(t *testing.T) {
    data, err := os.ReadFile("../../docs/north-star/core-spec.md")
    if err != nil || string(data) != "changed\n" { t.Fatal("doc assertion input missing", err) }
}
`)
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "doc dispatch")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "docs/north-star/core-spec.md", "changed\n")
	// The fixture declares neither lint tool. Unwanted lint setup or execution fails before successful dispatch.
	for _, phase := range []string{"code", "all"} {
		r := invoke(t, root, "--phase", phase)
		if r.err != nil || !strings.Contains(r.out, "limits executed") {
			t.Fatalf("doc-only dispatch ran code work or omitted limits: %+v", r)
		}
		if strings.Contains(r.out, "example.com/check-fixture/internal/cli") != (phase == "all") {
			t.Fatalf("doc-only assertions did not follow the phase: phase=%s result=%+v", phase, r)
		}
		for _, required := range []string{"security", "limits"} {
			if !strings.Contains(r.stderr, "phase="+required+" ") {
				t.Fatalf("doc-only dispatch omitted %s: %+v", required, r)
			}
		}
	}
}

func TestDynamicHostConsumersRerunAfterWarmTests(t *testing.T) {
	for _, consumer := range []struct{ dir, pkg, host string }{
		{"sdk/providertest", "providertest", "../.."},
		{"testdata/providers/standalone", "standalone", "../../.."},
		{"testdata/providers/standalone-named", "standalone", "../../.."},
	} {
		t.Run(consumer.dir, func(t *testing.T) {
			root := fixture(t)
			put(t, root, consumer.dir+"/dynamic_test.go", "package "+consumer.pkg+`
import ("os/exec"; "testing")
func TestDynamicHost(t *testing.T) {
    data, err := exec.Command("go", "-C", "`+consumer.host+`", "run", "./cmd/ncly").CombinedOutput()
    if err != nil || string(data) != "valid\n" { t.Fatal("dynamic host defect reached", string(data), err) }
}
`)
			put(t, root, "cmd/ncly/main.go", "package main\nimport \"fmt\"\nfunc main() { fmt.Println(\"valid\") }\n")
			testGit(t, root, "add", ".")
			testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "dynamic consumer")
			testGit(t, root, "tag", "-f", "base")
			put(t, root, "cmd/ncly/main.go", "package main\nimport \"fmt\"\nfunc main() { fmt.Println(\"valid\") }\n// Changed host source.\n")
			if r := invoke(t, root, "--phase", "test"); r.err != nil {
				t.Fatalf("warming dynamic consumer failed: %+v", r)
			}
			put(t, root, "cmd/ncly/main.go", "package main\nimport \"fmt\"\nfunc main() { fmt.Println(\"broken\") }\n")
			if r := invoke(t, root, "--phase", "test"); r.err == nil || !strings.Contains(r.out, "dynamic host defect reached") {
				t.Fatalf("dynamic consumer reused a stale result or was omitted: %+v", r)
			}
		})
	}
}

// TestProviderTestKitRunsAlone proves that the parallel cases of sdk/providertest never load the
// cores beside cmd/ncly, whose pty scenarios then time out.
func TestProviderTestKitRunsAlone(t *testing.T) {
	root := fixture(t)
	for dir, pkg := range map[string]string{"cmd/ncly": "main", "sdk/providertest": "providertest"} {
		put(t, root, dir+"/alone_test.go", "package "+pkg+`
import ("os"; "testing"; "time")
func TestAlone(t *testing.T) {
    if err := os.Mkdir("../../busy", 0o755); err != nil { t.Fatal("ran beside the other package") }
    time.Sleep(2 * time.Second)
    if err := os.Remove("../../busy"); err != nil { t.Fatal(err) }
}
`)
	}
	if r := invoke(t, root, "--phase", "test"); r.err != nil || strings.Count(r.out, "ok ") < 2 {
		t.Fatalf("sdk/providertest shared the cores with cmd/ncly: %+v", r)
	}
}

// TestKeepGoingRunsEachTestBatch proves that a red core test never hides a red test kit.
func TestKeepGoingRunsEachTestBatch(t *testing.T) {
	root := fixture(t)
	for dir, pkg := range map[string]string{"cmd/ncly": "main", "sdk/providertest": "providertest"} {
		put(t, root, dir+"/red_test.go", "package "+pkg+"\nimport \"testing\"\nfunc TestRed(t *testing.T) { t.Fatal(\"red in "+dir+"\") }\n")
	}
	for _, tc := range []struct {
		args []string
		kit  bool
	}{{[]string{"--phase", "test"}, false}, {[]string{"--phase", "test", "--keep-going"}, true}} {
		r := invoke(t, root, tc.args...)
		if r.err == nil || !strings.Contains(r.out, "red in cmd/ncly") || strings.Contains(r.out, "red in sdk/providertest") != tc.kit {
			t.Errorf("%v: want the red kit reported %t: %+v", tc.args, tc.kit, r)
		}
	}
}
