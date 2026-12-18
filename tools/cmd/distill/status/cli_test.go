package status

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

	"github.com/pascalandy/nicely/tools/cmd/distill/review"
)

func TestStatusCLI(t *testing.T) {
	dir, err := filepath.EvalSymlinks(testutil.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "distill")
	if out, err := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	put := func(path, text string) string {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	}
	const versions = "format_version=1\ncontract_version=1\n"
	const folder = "providers/qpdf/"
	inv := versions + "[tool]\nrequested='qpdf'\nexecutable='qpdf'\npublic_name='qpdf'\nversion='1'\n"
	for _, id := range []string{"fetch-report", "parse-report"} {
		inv += fmt.Sprintf("[[sources]]\nid=%[1]q\nkind='help'\nrevision='1'\nsha256=%[2]q\nlocation=%[1]q\nitems=[%[1]q]\n[[jobs]]\nid=%[1]q\nclass='command'\ndepends_on=[]\n[[coverage]]\nid=%[1]q\nsource_id=%[1]q\nkind='operation'\nsource=%[1]q\nflags=[]\ntarget='result'\njob=%[1]q\n", id, put(folder+id, id))
	}
	pin := put(folder+"selection.toml", versions+fmt.Sprintf("inventory_sha256=%q\nrequest='all'\n[[waves]]\nid=1\nchosen='all'\nselected=['fetch-report','parse-report']\n", put(folder+"inventory.toml", inv)))
	put(folder+"selection.sha256", pin)
	progress := versions + fmt.Sprintf("skill=%q\nselection_sha256=%q\n", strings.Repeat("a", 40), pin) + `[[jobs]]
id='fetch-report'
class='command'
source='fetch-report'
status='blocked'
owner='human'
wave=1
last_failure='missing-key in /private/location'
[[jobs]]
id='parse-report'
source='parse-report'
class='command'
command='qpdf parse'
status='tested'
tool_version='1'
evidence='live_test.go:3'
wave=1
owner='writer'
`
	put(folder+"progress.toml", progress)
	put("tools/placeholder", "")
	put("docs/tool-graph/graph.toml", "[tool.qpdf]\nkind='cli'\n")
	run := func(ok bool, args ...string) string {
		cmd := exec.Command(bin, args...)
		cmd.Dir = filepath.Join(dir, "tools")
		data, err := cmd.CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v: %v %s", args, err, data)
		}
		return string(data)
	}
	initial := run(true, "status", "qpdf")
	put("docs/tool-graph/graph.toml", "[tool.qpdf]\nkind='cli'\n[tool.other]\nkind='cli'\n")
	if run(true, "status", "qpdf") != initial {
		t.Fatal("unrelated tool changed status")
	}
	workspace := filepath.Join(dir, "trial")
	run(true, "init", "qpdf", "--mode", "extend", "--attempt", "trial", "--workspace", workspace, "--input", filepath.Join(dir, folder), "--selection-sha256", pin)
	snapshot := func() string {
		h := sha256.New()
		if err := filepath.WalkDir(workspace, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			_, _ = fmt.Fprint(h, path, info.Mode(), info.ModTime())
			if d.IsDir() {
				return nil
			}
			b, err := os.ReadFile(path)
			h.Write(b)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return string(h.Sum(nil))
	}
	args := []string{"status", "qpdf", "--workspace", workspace}
	before := snapshot()
	if got := run(true, args...); got != initial || run(true, args...) != got || snapshot() != before {
		t.Fatal("changed workspace or divergent status", got, initial)
	}
	var report Report
	if err := json.Unmarshal([]byte(initial), &report); err != nil || report.Tested != 0 || report.Phase != "verifying" || report.Next == nil || *report.Next != (action{"parse-report", "verify-job"}) || len(report.HumanActions) != 1 || report.HumanActions[0].Obstacle != "missing-key" || strings.Contains(initial, "/private") || !strings.Contains(initial, `"sources":["parse-report"]`) {
		t.Fatal(initial, err)
	}
	// A pinned but duplicate report cannot establish a pass.
	receipt := `{"Job":"parse-report","Assertion":"parse-report","Passed":true,"Clean":true}`
	data := `{"Clean":true,"Receipts":[` + receipt + "," + receipt + "]}"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	put("trial/live-report.sha256", digest)
	put("trial/evidence/live/"+digest+".json", data)
	if run(true, args...) != initial {
		t.Fatal("duplicate receipt earned credit")
	}
	// Replaying an unfinished attempt outside a clean checkout retains open findings and round numbers.
	owner, err := os.ReadFile(filepath.Join(workspace, ".owner.json"))
	if err != nil {
		t.Fatal(err)
	}
	rev := strings.Repeat("a", 40)
	event := review.Event{Attempt: "trial", SelectionSHA256: pin, Author: "author", Coordinator: "coordinator", Revision: rev, Review: &review.Diff{TestedRevision: rev, Verdict: "reject", Findings: map[string]review.Finding{"check access": {Kind: "should"}}, Checks: map[string]string{"describe": "pass", "doctor": "pass", "dry-run": "pass", "live": "pass", "check": "pass"}}}
	var log string
	for i, scope := range []string{"full", "follow-up"} {
		event.Round, event.Session, event.Review.Scope = i+1, scope, scope
		line, _ := json.Marshal(event)
		log += string(line) + "\n"
	}
	put("trial/review.jsonl", log)
	put("trial/review.head", fmt.Sprintf("%x\n", sha256.Sum256(append(owner, log...))))
	if got := run(true, args...); !strings.Contains(got, `"review_round":2`) || !strings.Contains(got, `"findings":["check access"]`) {
		t.Fatal(got)
	}
	put("trial/review.head", "invalid")
	if got := run(false, args...); !strings.Contains(got, "review.head") {
		t.Fatal(got)
	}
	put("trial/records/progress.toml", strings.Replace(progress, "owner='human'", "owner=27", 1))
	diagnostic := run(false, args...)
	for _, key := range []string{"progress.toml", "owner", "fetch-report", "string"} {
		if !strings.Contains(diagnostic, key) {
			t.Fatal(diagnostic)
		}
	}
}
