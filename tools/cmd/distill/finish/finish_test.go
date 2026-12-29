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
		rows += fmt.Sprintf("[[jobs]]\nid=%[1]q\nsource=%[1]q\nclass='command'\ncommand='qpdf %[1]s'\nstatus='tested'\nwave=%[2]d\nowner='author'\ntool_version='1'\nevidence='result'\n", id, i+1)
	}
	pin := put("selection.toml", versions+fmt.Sprintf("inventory_sha256=%q\nrequest='first'\n[[waves]]\nid=1\nchosen='first'\nselected=['check']\n[[waves]]\nid=2\nchosen='last'\nselected=['last']\n", put("inventory.toml", inv)))
	frozen, ds := selection.Freeze(files, pin)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	progress := versions + fmt.Sprintf("skill=%q\nselection_sha256=%q\n", strings.Repeat("a", 40), pin) + rows
	for _, tc := range []struct{ input, want string }{
		{progress, ""},
		{strings.Replace(progress, "status='tested'", "status='blocked'\nlast_failure='missing access'", 1), "earlier waves: [check]; bring each to tested through the job transitions"},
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
	// The whole message, so that no added instruction can skip a job transition.
	blocked, _ := records.DecodeProgress("progress.toml", []byte(strings.Replace(progress, "status='tested'", "status='blocked'\nlast_failure='missing access'", 1)))
	const message = "selected jobs not tested in progress.toml, including earlier waves: [check]; bring each to tested through the job transitions once its live receipt passes"
	if err := progressCheck(frozen, blocked, "1"); err == nil || err.Error() != message {
		t.Fatalf("wanted %q, got %v", message, err)
	}
	for _, tc := range []struct {
		name, candidate, want string
		fields                []string
	}{
		{"matching", progress, "missing live proof", nil},
		{"missing intake", progress, "correct candidate intake", nil},
		{"schema debt", progress, "schema_incomplete", nil},
		{"safety debt", progress, "live_missing_dry_run", nil},
		{"plan drift", progress, "live_schema_drift", nil},
		{"bad evidence", strings.Replace(progress, "evidence='result'", "evidence='live:wrong'", 1), "evidence", nil},
		{"status", strings.Replace(progress, "status='tested'", "status='implemented'", 1), "candidate status implemented differs from workspace status tested", []string{"check"}},
		{"missing row", strings.Replace(progress, rows[:strings.Index(rows, "[[jobs]]\nid=\"last\"")], "", 1), "candidate status missing row", []string{"check"}},
		{"missing record", "", "restore the progress record", nil},
		{"selection", strings.Replace(progress, pin, strings.Repeat("b", 64), 1), "selection_sha256", []string{"correct"}},
		{"wrong wave", strings.Replace(progress, "wave=1", "wave=2", 1), "check", []string{"wave", "correct"}},
		{"old version", strings.Replace(progress, "tool_version='1'", "tool_version='old'", 1), "check", []string{"tool_version", "repeat"}},
		{"missing selection", progress, "selection.toml", nil},
		{"missing pin", progress, "selection.sha256", nil},
		{"different selection", progress, "selection.sha256", nil},
		{"changed inventory", progress, "inventory", nil},
		{"changed source", progress, "inventory.toml", []string{"sources[0].sha256"}},
		{"source symlink", progress, "check", []string{"regular file"}},
		{"progress symlink", progress, "progress.toml", []string{"regular file"}},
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
			provider := filepath.Join(repo, "providers/qpdf")
			if err := os.MkdirAll(provider, 0o700); err != nil {
				t.Fatal(err)
			}
			writeReviewFixture(t, provider, tc.name)
			for name, file := range files {
				if tc.name == "missing selection" && name == "selection.toml" {
					continue
				}
				data := file.Data
				if tc.name == "different selection" && name == "selection.toml" {
					data = append(append([]byte{}, data...), '\n')
				}
				if tc.name == "changed inventory" && name == "inventory.toml" || tc.name == "changed source" && name == "check" {
					data = append(append([]byte{}, data...), '\n')
				}
				if err := os.WriteFile(filepath.Join(provider, name), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			candidatePin := pin
			if tc.name == "different selection" {
				candidatePin = digest(append(append([]byte{}, files["selection.toml"].Data...), '\n'))
			}
			if tc.name != "missing pin" {
				if err := os.WriteFile(filepath.Join(provider, "selection.sha256"), []byte(candidatePin), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.candidate != "" {
				path := filepath.Join(repo, "providers/qpdf/progress.toml")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.candidate), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "source symlink" || tc.name == "progress symlink" {
				name, target := "check", "check"
				if tc.name == "progress symlink" {
					name, target = "progress.toml", "saved-progress"
					if err := os.WriteFile(filepath.Join(provider, target), []byte(progress), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Remove(filepath.Join(provider, name)); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, filepath.Join(provider, name)); err != nil {
					t.Fatal(err)
				}
			}
			git("add", "providers/qpdf")
			git("-c", "core.hooksPath="+os.DevNull, "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "commit", "-qm", "Prepare candidate", "--allow-empty")
			revision := git("rev-parse", "HEAD")
			if tc.name == "matching" {
				if err := os.WriteFile(filepath.Join(provider, "selection.toml"), []byte("uncommitted"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err = Check(w, live.Binding{Repository: repo, Tool: "qpdf", Version: "1", SelectionSHA256: pin}, live.Plan{Build: workspace.Build{Revision: revision}}, frozen)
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

func TestDistilledProviderClients(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "providers"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, "providers", entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "selection.toml")); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "client")); err != nil {
			continue
		}
		checked++
		if err := ClientBoundary(dir, entry.Name()); err != nil {
			t.Errorf("providers/%s: %v", entry.Name(), err)
		}
	}
	if checked == 0 {
		t.Fatal("found no distilled providers with client packages")
	}
}
