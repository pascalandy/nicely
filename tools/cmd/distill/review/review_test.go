package review

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func fixture(t *testing.T) (*workspace.Workspace, Binding, Event) {
	t.Helper()
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := workspace.Create(testutil.TempDir(t), "attempt")
	if err != nil {
		t.Fatal(err)
	}
	b := Binding{"attempt", strings.Repeat("a", 64), repo}
	git(t, b, "init", "-q")
	rev := commit(t, b, "first")
	e := Event{
		Attempt: b.Attempt, SelectionSHA256: b.SelectionSHA256, Revision: rev, Author: "writer", Coordinator: "lead", Session: "one", Round: 1,
		Review: &Diff{Scope: "full", Verdict: "approve", TestedRevision: rev, Checks: map[string]string{"describe": "pass", "doctor": "pass", "dry-run": "pass", "check": "pass", "live": "pass"}, Findings: map[string]Finding{}},
	}
	return w, b, e
}

func git(t *testing.T, b Binding, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = b.Repository, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + b.Repository, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, b Binding, text string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(b.Repository, "README"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, b, "add", "README")
	git(t, b, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", text)
	return git(t, b, "rev-parse", "HEAD")
}

func refused(t *testing.T, w *workspace.Workspace, b Binding, e *Event) {
	t.Helper()
	if _, err := Check(w, b, e); err == nil {
		t.Fatalf("unexpected acceptance: %+v", e)
	}
}

func TestApproval(t *testing.T) {
	w, b, e := fixture(t)
	for _, session := range []string{"", "writer", "lead", " one"} {
		e.Session = session
		refused(t, w, b, &e)
	}
	e.Session = "one"
	e.Review.Scope = "follow-up"
	refused(t, w, b, &e)
	e.Review.Scope = "full"
	e.Review.TestedRevision = "HEAD"
	refused(t, w, b, &e)
	e.Revision = "HEAD"
	refused(t, w, b, &e)
	e.Revision = git(t, b, "rev-parse", "HEAD")
	e.Review.TestedRevision = e.Revision
	r, err := Check(w, b, &e)
	if err != nil || r.ApprovedRevision != e.Revision || r.Diagnostic != "" {
		t.Fatal(r, err)
	}
	b.SelectionSHA256 = strings.Repeat("b", 64)
	refused(t, w, b, nil)
	b.SelectionSHA256 = e.SelectionSHA256
	git(t, b, "update-index", "--assume-unchanged", "README")
	refused(t, w, b, nil)
	git(t, b, "update-index", "--no-assume-unchanged", "README")
	for _, name := range []string{"README", "untracked"} {
		if err := os.WriteFile(filepath.Join(b.Repository, name), []byte("edited"), 0o600); err != nil {
			t.Fatal(err)
		}
		refused(t, w, b, nil)
		git(t, b, "add", name)
		refused(t, w, b, nil)
	}
	e.Revision = commit(t, b, "wording")
	r, err = Check(w, b, nil)
	if err != nil || !strings.Contains(r.Diagnostic, "stale") || r.ApprovedRevision != "" {
		t.Fatal(r, err)
	}
	e.Round, e.Review.Scope, e.Review.TestedRevision = 2, "follow-up", e.Revision
	refused(t, w, b, &e)
}

func TestBudget(t *testing.T) {
	for _, clean := range []bool{false, true} {
		w, b, e := fixture(t)
		for i := 1; i <= 5; i++ {
			e.Round, e.Session = i, fmt.Sprintf("reviewer-%d", i)
			e.Review.Findings["missing test"] = Finding{Kind: "should"}
			if i >= 4 {
				x := &Extension{Finding: "missing test", Reason: "check refusal handling"}
				if i == 5 {
					x = &Extension{CorrectionOf: e.Revision, Reason: "check correction"}
					e.Revision = commit(t, b, "correction")
					e.Review.TestedRevision = e.Revision
				}
				refused(t, w, b, &e)
				ext := e
				ext.Review, ext.Extension = nil, x
				for _, actor := range []string{"writer", "reviewer-1", "other"} {
					ext.Session = actor
					refused(t, w, b, &ext)
				}
				ext.Session = "lead"
				if r, err := Check(w, b, &ext); err != nil || r.ExtensionFor != i {
					t.Fatal(r, err)
				}
				refused(t, w, b, &ext)
			}
			want := i == 5 && clean
			if want {
				e.Review.Findings["missing test"] = Finding{Kind: "should", Resolution: "added test"}
			}
			r, err := Check(w, b, &e)
			if err != nil || r.Rounds != i || (r.Diagnostic == "") != want {
				t.Fatal(r, err)
			}
			if saved, err := Check(w, b, nil); err != nil || saved != r {
				t.Fatal(saved, err)
			}
			e.Review.Scope = "follow-up"
		}
		e.Round, e.Session = 6, "six"
		refused(t, w, b, &e)
		if !clean {
			// Removing a complete failed fifth round must never restore its spent extension.
			path := filepath.Join(w.Dir(), "review.jsonl")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, int64(bytes.LastIndexByte(raw[:len(raw)-1], '\n')+1)); err != nil {
				t.Fatal(err)
			}
			e.Round = 5
			e.Review.Findings["missing test"] = Finding{Kind: "should", Resolution: "retry"}
			refused(t, w, b, &e)
			refused(t, w, b, nil)
		}
		e.Session, e.Review, e.Extension = "lead", nil, &Extension{Finding: "missing test", Reason: "one more"}
		refused(t, w, b, &e)
	}
}

func TestFailedReviewCounts(t *testing.T) {
	for _, cause := range []string{"blocker", "hit", "execution", "diff"} {
		w, b, e := fixture(t)
		switch cause {
		case "execution":
			e.Review.Checks["doctor"] = "fail"
		case "diff":
			e.Review.Verdict = "reject"
		default:
			e.Review.Findings[cause] = Finding{Kind: cause}
		}
		r, err := Check(w, b, &e)
		if err != nil || r.Diagnostic == "" || r.ApprovedRevision != "" || r.Rounds != 1 {
			t.Fatal(cause, r, err)
		}
	}
}

func TestIncompleteHistory(t *testing.T) {
	for _, name := range []string{"review.jsonl", "review.head"} {
		w, b, e := fixture(t)
		if _, err := Check(w, b, &e); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(w.Dir(), name)
		if err := os.Truncate(path, 1); err != nil {
			t.Fatal(err)
		}
		refused(t, w, b, nil)
		if err := os.Rename(path, path+".saved"); err != nil {
			t.Fatal(err)
		}
		refused(t, w, b, nil)
		refused(t, w, b, &e)
	}
}
