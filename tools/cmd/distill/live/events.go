package live

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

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
	Job, ID      string
	Observed     Outcome
	AuditSHA256  string
	EqualDigest  string `json:",omitempty"`
	EqualMatched bool   `json:",omitempty"`
}

type event struct {
	Action, Test, Output string
}

const diagnosticPrefix = "DISTILL_DIAGNOSTIC "

func diagnosticLine(line string) (string, bool) {
	_, msg, found := strings.Cut(line, diagnosticPrefix)
	if !found {
		return "", false
	}
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "", false
	}
	return msg, true
}

func runTimeoutDuration(line string) (string, bool) {
	const prefix = "panic: test timed out after "
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	raw := strings.TrimPrefix(line, prefix)
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 || duration > time.Duration(runCeiling)*time.Second || duration.String() != raw {
		return "", false
	}
	return raw, true
}

func activeDistillCase(running map[string]bool, source string) string {
	if running[source] && strings.HasPrefix(source, "TestDistill/") {
		return source
	}
	for _, test := range slices.Sorted(maps.Keys(running)) {
		if strings.HasPrefix(test, "TestDistill/") {
			return test
		}
	}
	return ""
}

func testFailure(action, test string, lines []string) error {
	verb := "failed"
	if action == "skip" {
		verb = "skipped"
	}
	detail := strings.Join(lines, "; ")
	switch {
	case test != "" && detail != "":
		return fmt.Errorf("required test %s %s: %s", test, verb, detail)
	case test != "":
		return fmt.Errorf("required test %s %s", test, verb)
	case detail != "":
		return fmt.Errorf("required test %s: %s", verb, detail)
	default:
		return fmt.Errorf("required test %s", verb)
	}
}

// readEvents accepts only the fresh subprocess stream, with an executed and passing named test.
func readEvents(reader io.Reader) (map[string][]observation, error) {
	running, passed := map[string]bool{}, map[string]bool{}
	observed := map[string][]observation{}
	logs := map[string][]string{}
	var runTimeout, timeoutSource string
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
			if e.Action == "fail" && e.Test == "" && runTimeout != "" {
				if test := activeDistillCase(running, timeoutSource); test != "" {
					return nil, fmt.Errorf("required test %s run_timeout after %s", test, runTimeout)
				}
				return nil, fmt.Errorf("required test run_timeout after %s", runTimeout)
			}
			return nil, testFailure(e.Action, e.Test, logs[e.Test])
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
				if duration, ok := runTimeoutDuration(line); ok {
					runTimeout, timeoutSource = duration, e.Test
				}
				_, raw, found := strings.Cut(line, "DISTILL_OBSERVATION ")
				if !found {
					if msg, keep := diagnosticLine(line); keep && len(logs[e.Test]) < 20 {
						logs[e.Test] = append(logs[e.Test], msg)
					}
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
	if !passed[""] || !passed["TestDistill"] {
		return nil, fmt.Errorf("live tests did not pass")
	}
	return observed, nil
}

// mismatchCause describes the first difference between observed and expected outcomes.
func mismatchCause(a Assertion, o observation, wantDigest string) string {
	if o.Observed.Exit != a.Expected.Exit {
		if o.Observed.Code != "" {
			return fmt.Sprintf("exit %d (code %s), want %d", o.Observed.Exit, o.Observed.Code, a.Expected.Exit)
		}
		return fmt.Sprintf("exit %d, want %d", o.Observed.Exit, a.Expected.Exit)
	}
	if o.Observed.Code != a.Expected.Code {
		return fmt.Sprintf("code %q, want %q", o.Observed.Code, a.Expected.Code)
	}
	for _, k := range slices.Sorted(maps.Keys(a.Expected.Fields)) {
		got, ok := o.Observed.Fields[k]
		if !ok {
			return fmt.Sprintf("field %s missing", k)
		}
		if !reflect.DeepEqual(got, a.Expected.Fields[k]) {
			return fmt.Sprintf("field %s=%v, want %v", k, got, a.Expected.Fields[k])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(o.Observed.Fields)) {
		if _, ok := a.Expected.Fields[k]; !ok {
			return fmt.Sprintf("unexpected field %s", k)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(a.Expected.Files)) {
		want := a.Expected.Files[name]
		got, ok := o.Observed.Files[name]
		switch {
		case !ok:
			return fmt.Sprintf("file %s missing from observation", name)
		case got.Exists != want.Exists:
			return fmt.Sprintf("file %s Exists=%t, want %t", name, got.Exists, want.Exists)
		case got.Prefix != want.Prefix:
			return fmt.Sprintf("file %s Prefix=%q, want %q", name, got.Prefix, want.Prefix)
		case got.Same != want.Same:
			return fmt.Sprintf("file %s Same=%t, want %t", name, got.Same, want.Same)
		case got.SHA256 != want.SHA256:
			return fmt.Sprintf("file %s SHA256=%q, want %q", name, got.SHA256, want.SHA256)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(o.Observed.Files)) {
		if _, ok := a.Expected.Files[name]; !ok {
			return fmt.Sprintf("unexpected file %s", name)
		}
	}
	if wantDigest != "" {
		if o.EqualDigest != wantDigest {
			return fmt.Sprintf("equal digest %q, want %q", o.EqualDigest, wantDigest)
		}
		if !o.EqualMatched {
			return fmt.Sprintf("equal mismatch for digest %s", wantDigest)
		}
	} else if o.EqualDigest != "" || o.EqualMatched {
		return fmt.Sprintf("unexpected equal digest %q", o.EqualDigest)
	}
	return ""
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
			wantDigest, _ := equalDigest(a.Equal)
			for _, o := range observed[test] {
				if o.Job != a.Job || o.ID != a.ID {
					continue
				}
				cause := mismatchCause(a, o, wantDigest)
				ok := cause == ""
				receipt := Receipt{
					FormatVersion: ReceiptFormatVersion, ContractVersion: 1, Attempt: b.Attempt, Target: targetID(build), SelectionSHA256: b.SelectionSHA256,
					Revision: build.Revision, BinarySHA256: build.SHA256, CoreSHA256: build.CoreSHA256, Sidecars: sidecars, Tool: b.Tool, ToolVersion: b.Version, ToolSHA256: toolHash,
					Scope: b.Required, Job: a.Job, Assertion: a.ID, Test: test, Inputs: inputs, Expected: a.Expected, Observed: o.Observed, Passed: ok, AuditSHA256: o.AuditSHA256, SemanticsSHA256: semantics(a),
					EqualDigest: o.EqualDigest, EqualMatched: o.EqualMatched,
				}
				if cause != "" {
					receipt.Cause = cause
				} else if o.Observed.Code != "" {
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
