package live

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// ReceiptFormatVersion is the ephemeral workspace receipt format version.
const ReceiptFormatVersion = 2

type Receipt struct {
	FormatVersion, ContractVersion             int
	Attempt, Target, SelectionSHA256, Revision string
	BinarySHA256, CoreSHA256                   string
	Sidecars                                   map[string]string
	Tool, ToolVersion, ToolSHA256              string
	Job, Test, Assertion                       string
	Inputs                                     map[string]string
	Scope                                      map[string][]string
	Expected, Observed                         Outcome
	Passed, Clean                              bool
	Cause, AuditSHA256, SemanticsSHA256        string
	EqualDigest                                string `json:",omitempty"`
	EqualMatched                               bool   `json:",omitempty"`
	Audit                                      string
	Programs                                   map[string]Companion `json:",omitempty"`
	Undeclared                                 []string             `json:",omitempty"`
}

func hash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func fileHash(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("artifact must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	// A model can be larger than the memory, so the bytes pass through.
	sum := sha256.New()
	_, err = io.Copy(sum, file)
	return fmt.Sprintf("%x", sum.Sum(nil)), errors.Join(err, file.Close())
}

func targetID(build workspace.Receipt) string {
	return build.Attempt + "/target/" + hash([]byte(build.Nonce))
}

func semantics(a Assertion) string {
	if len(a.Equal) > 0 {
		if canonical, _, err := canonicalEqual(a.Equal); err == nil {
			var norm map[string]json.RawMessage
			if json.Unmarshal(canonical, &norm) == nil {
				a.Equal = norm
			}
		}
	}
	raw, _ := json.Marshal(a)
	return hash(raw)
}

func auditData(r Receipt) []byte {
	r.Audit = ""
	raw, _ := json.Marshal(r)
	return raw
}

func matches(a, b Outcome) bool {
	return a.Exit == b.Exit && a.Code == b.Code && maps.EqualFunc(a.Fields, b.Fields, reflect.DeepEqual) && maps.Equal(a.Files, b.Files)
}

// Resolve checks a saved receipt against current artifacts, assertion semantics, and relevant input bytes.
// A test's location can change. Revision changes require a fresh execution in this implementation.
func Resolve(w *workspace.Workspace, b Binding, p Plan, a Assertion, r Receipt) error {
	refuse := func(field string) error {
		return fmt.Errorf("%s/%s: invalid or stale %s; execute the assertion again", a.Job, a.ID, field)
	}
	if err := approvedScope(b); err != nil {
		return err
	}
	if err := checkAssertion(a, p.Fixtures); err != nil {
		return fmt.Errorf("%s/%s: %w", a.Job, a.ID, err)
	}
	if b.Repository != "" {
		revision, err := sourceRevision(context.Background(), b.Repository)
		if err != nil || r.Revision != revision {
			return refuse("source revision")
		}
	}
	build, err := w.Verified()
	if err != nil {
		return refuse("build")
	}
	if r.FormatVersion != ReceiptFormatVersion || r.ContractVersion != 1 {
		return refuse("version")
	}
	if build.Attempt != b.Attempt || r.Attempt != b.Attempt || r.Target != targetID(build) {
		return refuse("attempt or target")
	}
	if !reflect.DeepEqual(r.Scope, b.Required) || r.SelectionSHA256 != b.SelectionSHA256 || len(b.Required[a.Job]) == 0 {
		return refuse("selection")
	}
	if r.Revision != build.Revision || r.BinarySHA256 != build.SHA256 || r.CoreSHA256 != build.CoreSHA256 {
		return refuse("revision or binary")
	}
	sidecars := map[string]string{}
	for path, digest := range build.Sidecars {
		sidecars[strings.TrimPrefix(path, filepath.Dir(build.Executable)+string(filepath.Separator))] = digest
	}
	if len(r.Sidecars) == 0 || !maps.Equal(r.Sidecars, sidecars) {
		return refuse("sidecars")
	}
	program, err := filepath.EvalSymlinks(p.Program)
	if err != nil {
		return refuse("tool")
	}
	if info, err := os.Stat(program); err != nil || info.Mode()&0o111 == 0 {
		return refuse("tool permissions")
	}
	toolHash, err := fileHash(program)
	if err != nil || r.Tool != b.Tool || r.ToolVersion != b.Version || r.ToolSHA256 != toolHash {
		return refuse("tool")
	}
	if current, err := companions(b, p); err != nil || !maps.Equal(r.Programs, current) {
		return refuse("tool")
	}
	matched := false
	for _, c := range p.Cases {
		for _, candidate := range c.Assertions {
			if !c.Skip && candidate.Job == a.Job && candidate.ID == a.ID && semantics(candidate) == semantics(a) {
				matched = true
			}
		}
	}
	if !matched || r.Job != a.Job || r.Assertion != a.ID || r.Test == "" || r.SemanticsSHA256 != semantics(a) {
		return refuse("assertion")
	}
	if r.Audit != "evidence/live/observations/"+hash(auditData(r))+".json" {
		return refuse("audit")
	}
	root, err := os.OpenRoot(w.Dir())
	if err != nil {
		return refuse("audit")
	}
	data, readErr := root.ReadFile(r.Audit)
	closeErr := root.Close()
	if readErr != nil || closeErr != nil || string(data) != string(auditData(r)) {
		return refuse("audit")
	}
	if current, err := inputsOf(p); err != nil || !maps.Equal(current, r.Inputs) {
		return refuse("inputs")
	}
	wantDigest, err := equalDigest(a.Equal)
	if err != nil {
		return refuse("equal")
	}
	equalOK := (wantDigest == "" && r.EqualDigest == "" && !r.EqualMatched) ||
		(wantDigest != "" && r.EqualDigest == wantDigest && r.EqualMatched)
	if !r.Passed || !r.Clean || !digest.MatchString(r.AuditSHA256) || !matches(r.Expected, a.Expected) || !matches(r.Observed, a.Expected) || !equalOK {
		return refuse("outcome or cleanup")
	}
	return nil
}

func saveReport(w *workspace.Workspace, report *Report) (resultErr error) {
	for _, receipt := range report.Receipts {
		if receipt.Clean != report.Clean {
			return fmt.Errorf("receipt and report disagree about cleanup")
		}
	}
	root, err := os.OpenRoot(w.Dir())
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, root.Close()) }()
	if err := root.MkdirAll("evidence/live/observations", 0o700); err != nil {
		return err
	}
	for i := range report.Receipts {
		r := &report.Receipts[i]
		raw := auditData(*r)
		r.Audit = "evidence/live/observations/" + hash(raw) + ".json"
		if err := writeOnce(root, r.Audit, raw); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return writeOnce(root, "evidence/live/"+hash(raw)+".json", raw)
}

func writeOnce(root *os.Root, path string, raw []byte) error {
	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		old, err := root.ReadFile(path)
		if err != nil || !bytes.Equal(old, raw) {
			return fmt.Errorf("saved live evidence differs from the observed result")
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	return errors.Join(err, file.Close())
}
