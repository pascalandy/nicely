package finish

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestPriorWave(t *testing.T) {
	files := fstest.MapFS{}
	const versions = "format_version=1\ncontract_version=1\n"
	put := func(name, s string) string { files[name] = &fstest.MapFile{Data: []byte(s)}; return digest([]byte(s)) }
	inv := versions + "[tool]\nrequested='qpdf'\npublic_name='qpdf'\nexecutable='qpdf'\nversion='1'\n"
	rows := ""
	for i, id := range []string{"check", "last"} {
		inv += fmt.Sprintf("[[sources]]\nid=%[1]q\nkind='help'\nrevision='1'\nsha256=%[2]q\nlocation=%[1]q\nitems=[%[1]q]\n[[jobs]]\nid=%[1]q\nclass='command'\ndepends_on=[]\n[[coverage]]\nid=%[1]q\nsource_id=%[1]q\nkind='operation'\nsource=%[1]q\nflags=[]\ntarget='result'\njob=%[1]q\n", id, put(id, id))
		rows += fmt.Sprintf("[[jobs]]\nid=%[1]q\nsource=%[1]q\nclass='command'\ncommand=%[1]q\nstatus='tested'\nwave=%[2]d\nowner='author'\ntool_version='1'\nevidence='result'\n", id, i+1)
	}
	pin := put("selection.toml", versions+fmt.Sprintf("inventory_sha256=%q\nrequest='first'\n[[waves]]\nid=1\nchosen='first'\nselected=['check']\n[[waves]]\nid=2\nchosen='last'\nselected=['last']\n", put("inventory.toml", inv)))
	frozen, ds := selection.Freeze(files, pin)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	progress := versions + fmt.Sprintf("skill=%q\nselection_sha256=%q\n", strings.Repeat("a", 40), pin) + rows
	for _, tc := range []struct{ input, want string }{
		{progress, ""},
		{strings.Replace(progress, "status='tested'", "status='blocked'\nlast_failure='missing access'", 1), "check"},
		{strings.Replace(progress, "tool_version='1'", "tool_version='old'", 1), "check"},
		{strings.Replace(progress, "wave=1", "wave=2", 1), "check"},
	} {
		p, ds := records.DecodeProgress("progress.toml", []byte(tc.input))
		if len(ds) != 0 {
			t.Fatal(ds)
		}
		err := progressCheck(frozen, p, "1")
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Fatalf("wanted %q, got %v", tc.want, err)
		}
	}
	for _, tc := range []struct {
		name, candidate, want string
		fields                []string
	}{
		{"matching", progress, "missing live proof", nil},
		{"status", strings.Replace(progress, "status='tested'", "status='implemented'", 1), "candidate status implemented differs from workspace status tested", []string{"check"}},
		{"missing row", strings.Replace(progress, rows[:strings.Index(rows, "[[jobs]]\nid=\"last\"")], "", 1), "candidate status missing row", []string{"check"}},
		{"missing record", "", "restore the progress record", nil},
		{"selection", strings.Replace(progress, pin, strings.Repeat("b", 64), 1), "selection_sha256", []string{"correct"}},
		{"wrong wave", strings.Replace(progress, "wave=1", "wave=2", 1), "check", []string{"wave", "correct"}},
		{"old version", strings.Replace(progress, "tool_version='1'", "tool_version='old'", 1), "check", []string{"tool_version", "repeat"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := testutil.TempDir(t)
			w, err := workspace.Create(base, "attempt")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(w.Dir(), "records"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(w.Dir(), "records/progress.toml"), []byte(progress), 0o600); err != nil {
				t.Fatal(err)
			}
			repo := filepath.Join(base, "candidate")
			if err := os.Mkdir(repo, 0o700); err != nil {
				t.Fatal(err)
			}
			git := func(args ...string) string {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = repo
				cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + repo, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %s: %v", args, out, err)
				}
				return strings.TrimSpace(string(out))
			}
			git("init", "-q")
			if tc.candidate != "" {
				path := filepath.Join(repo, "providers/qpdf/progress.toml")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.candidate), 0o600); err != nil {
					t.Fatal(err)
				}
				git("add", "providers/qpdf/progress.toml")
			}
			git("-c", "core.hooksPath="+os.DevNull, "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "commit", "-qm", "Prepare candidate", "--allow-empty")
			revision := git("rev-parse", "HEAD")
			err = Check(w, live.Binding{Repository: repo, Tool: "qpdf", Version: "1"}, live.Plan{Build: workspace.Build{Revision: revision}}, frozen)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q, got %v", tc.want, err)
			}
			for _, field := range tc.fields {
				if !strings.Contains(err.Error(), field) {
					t.Errorf("missing %q in %v", field, err)
				}
			}
		})
	}
}

func TestRegistration(t *testing.T) {
	repo := t.TempDir()
	files := map[string]string{"docs/tool-graph/graph.toml": "[tool.qpdf]\nkind='cli'\nstatus='distilled'\nprovider='qpdf'", "skills/use-nicely/SKILL.md": "---\nname: use-nicely\ndescription: Inspect PDFs with qpdf\n---\n", "providers/qpdf/client/main.go": "package client\nimport \"os/exec\"\n", "providers/qpdf/app.go": "package qpdf\nimport \"github.com/pascalandy/nicely/providers/qpdf/client\"\n"}
	write := func(name, value string) {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range files {
		write(k, v)
	}
	if err := registrations(repo, "qpdf", "qpdf"); err != nil {
		t.Fatal(err)
	}
	for k, v := range files {
		write(k, "")
		if registrations(repo, "qpdf", "qpdf") == nil {
			t.Errorf("accepted missing %s", k)
		}
		write(k, v)
	}
	for _, change := range []struct{ path, from, to string }{
		{"docs/tool-graph/graph.toml", "kind='cli'", "kind='library'"},
		{"docs/tool-graph/graph.toml", "kind='cli'", "kind='cli'\nexecutable='other'"},
		{"skills/use-nicely/SKILL.md", "Inspect PDFs with qpdf", "qpdf"},
	} {
		original := files[change.path]
		write(change.path, strings.ReplaceAll(original, change.from, change.to))
		if registrations(repo, "qpdf", "qpdf") == nil {
			t.Errorf("accepted invalid registration %s", change.to)
		}
		write(change.path, original)
	}
	// The entry named as the tool decides alone, so another entry of the provider cannot replace it.
	second := "\n[tool.Other]\nkind='cli'\nstatus='distilled'\nprovider='qpdf'\nexecutable='qpdf'"
	write("docs/tool-graph/graph.toml", strings.ReplaceAll(files["docs/tool-graph/graph.toml"], "kind='cli'", "kind='cli'\nexecutable='other'")+second)
	if registrations(repo, "qpdf", "qpdf") == nil {
		t.Error("accepted another entry in place of the tool's own")
	}
	// A tool named as requested is found by its provider, and its executable still counts.
	write("docs/tool-graph/graph.toml", "[tool.QPDF-Tool]\nkind='cli'\nstatus='distilled'\nprovider='qpdf'\nexecutable='other'")
	if file, err := Registered(repo, "qpdf", "qpdf"); err == nil || file != GraphFile {
		t.Errorf("accepted another executable: %v in %q", err, file)
	}
	if _, err := Registered(repo, "qpdf", "other"); err != nil {
		t.Error(err)
	}
	// The description names the tool, by its public name or by its name in the graph, with a qpdf job.
	for description, want := range map[string]bool{
		"Inspect PDFs with qpdf": true, "Inspect PDFs with QPDF-Tool": true,
		"Inspect PDFs with a tool": false, "Merge files with qpdf": false,
	} {
		write("skills/use-nicely/SKILL.md", "---\nname: use-nicely\ndescription: "+description+"\n---\n")
		if file, err := Registered(repo, "qpdf", ""); (err == nil) != want || !want && file != GuideFile {
			t.Errorf("description %q: %v in %q", description, err, file)
		}
	}
	for k, v := range files {
		write(k, v)
	}
	for _, pkg := range []string{"golang.org/x/sys/unix", "os/exec", "net/http", "github.com/pascalandy/nicely/sdk/runner", "github.com/pascalandy/nicely/sdk/wrap"} {
		write("providers/qpdf/bypass.go", fmt.Sprintf("package qpdf\nimport alias %q\n", pkg))
		if registrations(repo, "qpdf", "qpdf") == nil {
			t.Errorf("accepted bypass via %s", pkg)
		}
	}
}

func TestReport(t *testing.T) {
	r := live.Report{Clean: true, Receipts: []live.Receipt{{Job: "a", Assertion: "one", Clean: true, Passed: true}}}
	if _, err := index(r); err != nil {
		t.Fatal(err)
	}
	r.Clean = false
	if _, err := index(r); err == nil {
		t.Fatal("accepted failed cleanup")
	}
	r.Clean = true
	r.Receipts = append(r.Receipts, r.Receipts[0])
	if _, err := index(r); err == nil {
		t.Fatal("duplicate assertion")
	}
}
