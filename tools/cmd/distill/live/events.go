package live

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

type Report struct {
	Receipts []Receipt
	Missing  []string
	Clean    bool
	// Undeclared names the programs of the manifest that the approved inventory does not name.
	Undeclared []string `json:",omitempty"`
}

type observation struct {
	Job, ID     string
	Observed    Outcome
	AuditSHA256 string
}

type event struct {
	Action, Test, Output string
}

// readEvents accepts only the fresh subprocess stream, with an executed and passing named test.
func readEvents(reader io.Reader) (map[string][]observation, error) {
	running, passed := map[string]bool{}, map[string]bool{}
	observed := map[string][]observation{}
	seen := map[[2]string]bool{}
	// test2json splits long lines and may interleave output from parallel tests.
	const maxLine = 4 << 20
	pending := map[string][]byte{}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), maxLine)
	for scanner.Scan() {
		var e event
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("invalid go test event")
		}
		// Go writes this mark on the line of the package. A file of a test can have it in its name.
		if e.Action != "output" && e.Test == "" && strings.Contains(e.Output, "(cached)") {
			return nil, fmt.Errorf("cached test events cannot prove execution")
		}
		switch e.Action {
		case "start":
			running[""] = true
		case "run":
			running[e.Test] = true
		case "skip", "fail":
			return nil, fmt.Errorf("required test skipped or failed")
		case "pass":
			if len(pending[e.Test]) != 0 {
				return nil, fmt.Errorf("unfinished test output")
			}
			passed[e.Test] = running[e.Test]
			delete(running, e.Test)
		case "output":
			for rest := e.Output; rest != ""; {
				part, tail, complete := strings.Cut(rest, "\n")
				if len(part) > maxLine-len(pending[e.Test]) {
					return nil, fmt.Errorf("test output line too long")
				}
				if !complete {
					if !running[e.Test] {
						return nil, fmt.Errorf("fragment outside running test")
					}
					pending[e.Test] = append(pending[e.Test], part...)
					break
				}
				rest = tail
				line := part
				if prefix := pending[e.Test]; len(prefix) != 0 {
					line = string(append(prefix, part...))
					delete(pending, e.Test)
				}
				if e.Test == "" && strings.Contains(line, "(cached)") {
					return nil, fmt.Errorf("cached test events cannot prove execution")
				}
				_, raw, found := strings.Cut(line, "DISTILL_OBSERVATION ")
				if !found {
					continue
				}
				var o observation
				if !running[e.Test] || json.Unmarshal([]byte(strings.TrimSpace(raw)), &o) != nil {
					return nil, fmt.Errorf("observation without executed test")
				}
				id := [2]string{o.Job, o.ID}
				if seen[id] || !strings.HasPrefix(e.Test, "TestDistill/") || !digest.MatchString(o.AuditSHA256) {
					return nil, fmt.Errorf("invalid or duplicate observation")
				}
				seen[id] = true
				observed[e.Test] = append(observed[e.Test], o)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(pending) != 0 {
		return nil, fmt.Errorf("unfinished test output")
	}
	for test := range observed {
		if !passed[test] {
			return nil, fmt.Errorf("unfinished test")
		}
	}
	if len(observed) == 0 || !passed[""] || !passed["TestDistill"] {
		return nil, fmt.Errorf("live tests did not pass")
	}
	return observed, nil
}

func compare(b Binding, p Plan, build workspace.Receipt, inputs map[string]string, toolHash string, observed map[string][]observation) Report {
	r := Report{}
	passed := map[string]bool{}
	sidecars := map[string]string{}
	for path, digest := range build.Sidecars {
		sidecars[strings.TrimPrefix(path, filepath.Dir(build.Executable)+string(filepath.Separator))] = digest
	}
	for _, c := range p.Cases {
		test := "TestDistill/" + c.ID
		for _, a := range c.Assertions {
			for _, o := range observed[test] {
				if o.Job != a.Job || o.ID != a.ID {
					continue
				}
				ok := matches(o.Observed, a.Expected)
				receipt := Receipt{
					FormatVersion: 1, ContractVersion: 1, Attempt: b.Attempt, Target: targetID(build), SelectionSHA256: b.SelectionSHA256,
					Revision: build.Revision, BinarySHA256: build.SHA256, CoreSHA256: build.CoreSHA256, Sidecars: sidecars, Tool: b.Tool, ToolVersion: b.Version, ToolSHA256: toolHash,
					Scope: b.Required, Job: a.Job, Assertion: a.ID, Test: test, Inputs: inputs, Expected: a.Expected, Observed: o.Observed, Passed: ok, AuditSHA256: o.AuditSHA256, SemanticsSHA256: semantics(a),
				}
				if o.Observed.Code != "" {
					receipt.Cause = "provider reported " + o.Observed.Code
				}
				r.Receipts = append(r.Receipts, receipt)
				passed[a.Job+"/"+a.ID] = ok
			}
		}
	}
	for job, ids := range b.Required {
		for _, id := range ids {
			if !passed[job+"/"+id] {
				r.Missing = append(r.Missing, job+"/"+id)
			}
		}
	}
	// An added assertion must pass too: a plan cannot keep a failed proof beside the required ones.
	for _, c := range p.Cases {
		for _, a := range c.Assertions {
			if key := a.Job + "/" + a.ID; !passed[key] && !slices.Contains(r.Missing, key) {
				r.Missing = append(r.Missing, key)
			}
		}
	}
	slices.Sort(r.Missing)
	return r
}
