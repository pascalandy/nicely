package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func TestDistillationRecords(t *testing.T) {
	root := fixture(t)
	// Use the real decoder in a disposable repository with a single provider record.
	// The real tools module has no dependency on the fixture module.
	put(t, root, "tools/cmd/read/main.go", "package main\nfunc main() {}\n")
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join("../..", name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, "tools/"+name, string(data))
	}
	if err := os.CopyFS(filepath.Join(root, "tools/cmd/distill/records"), os.DirFS("../distill/records")); err != nil {
		t.Fatal(err)
	}
	put(t, root, "tools/cmd/distill/check_test.go", `package main
import ("os"; "testing"; "github.com/pascalandy/nicely/tools/cmd/distill/records")
func TestProviderRecords(t *testing.T) {
    const name = "../../../providers/qpdf/progress.toml"
    data, err := os.ReadFile(name)
    if err != nil { t.Fatal(err) }
    if _, ds := records.DecodeProgress(name, data); len(ds) != 0 { t.Fatal(ds) }
}
`)
	put(t, root, "sdk/i18n/rules.go", "package i18n\nconst Value = 1\n")
	put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
	put(t, root, "scripts/check.sh", "go -C tools test -count=1 ./cmd/... -run '^TestProviderRecords$'\n")
	const progress = "providers/qpdf/progress.toml"
	const record = `skill="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
waves=[{id=1,chosen="all"}]
[[jobs]]
id="check"
class="command"
source="qpdf"
command="qpdf check"
status="implemented"
wave=1
owner=`
	put(t, root, progress, record+"'before'")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "distill consumer")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, progress, record+"'after'")
	p := planned(t, root)
	if p.Tier != "affected" || len(p.Targets) != 1 || p.Targets[0].Dir != "tools/cmd/distill" || !p.Targets[0].Fresh || !p.Targets[0].TestsOnly {
		t.Fatalf("lost uncached record validation: %+v", p)
	}
	if r := invoke(t, root, "--phase", "test"); r.err != nil {
		t.Fatalf("valid unfinished progress failed: %+v", r)
	}
	invalid := record + "17"
	if _, ds := records.DecodeProgress(progress, []byte(invalid)); len(ds) != 1 || ds[0].Field != "jobs[0].owner" {
		t.Fatalf("numeric owner fixture: %v", ds)
	}
	put(t, root, progress, invalid)
	for _, tier := range []string{"affected", "full"} {
		t.Run(tier, func(t *testing.T) {
			args := []string{"--phase", "test"}
			if tier == "full" {
				if _, err := exec.LookPath("gitleaks"); err != nil {
					t.Skip("gitleaks is required for full dispatch")
				}
				args = []string{"--full"}
			}
			r := invoke(t, root, args...)
			if r.err == nil || !strings.Contains(r.out, "jobs[0].owner") {
				t.Fatalf("numeric owner escaped verification: %+v", r)
			}
		})
	}
	if err := os.Remove(filepath.Join(root, "providers/qpdf/progress.toml")); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"", "inventory.toml", "selection.toml", "selection.sha256"} {
		if input != "" {
			put(t, root, "providers/qpdf/"+input, "changed\n")
		}
		if p := planned(t, root); p.Tier != "affected" || len(p.Targets) != 1 || p.Targets[0].Dir != "tools/cmd/distill" {
			t.Fatalf("lost record owner for %q: %+v", input, p)
		}
	}
	// A saved source has two owners: the record tests check its fingerprint, and the provider package follows.
	put(t, root, "providers/qpdf/sources/manual.txt", "changed\n")
	if p := planned(t, root); p.Tier != "affected" || !hasTarget(p, "tools/cmd/distill") || !hasTarget(p, "providers/qpdf") || !hasTarget(p, "sdk/i18n") {
		t.Fatalf("lost the owners of a saved source: %+v", p)
	}
	put(t, root, "providers/qpdf/notes.txt", "changed\n")
	if p := planned(t, root); p.Tier != "full" {
		t.Fatalf("unknown provider input lost full coverage: %+v", p)
	}
}
