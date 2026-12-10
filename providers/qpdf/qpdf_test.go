package qpdf

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestWarningDetailLimitsLines(t *testing.T) {
	call := testCall(t, "rewrite")
	var lines []string
	for i := range 100 {
		lines = append(lines, fmt.Sprintf("Warning %d", i+1))
	}
	message := (&request{call: call}).warning(lines).Message
	_, detail, found := strings.Cut(message, "\n")
	want := append(slices.Clone(lines[:20]), "... (+80 more warnings)")
	if !found || !slices.Equal(strings.Split(detail, "\n"), want) {
		t.Fatalf("unexpected warning detail: %q", message)
	}
}

type testFiles struct {
	input, source, out string
}

type writeCase struct {
	path  string
	flags map[string]string
	lists map[string][]string
}

func writes(f testFiles) []writeCase {
	return []writeCase{
		{path: "json write"},
		{path: "json create"},
		{path: "json update", flags: fieldsOf("json-file", f.source)},
		{path: "page select", lists: map[string][]string{"source": {f.source}}},
		{path: "page split"},
		{path: "page rotate", lists: map[string][]string{"spec": {"+90:1-z"}}},
		{path: "page overlay", flags: fieldsOf("stamp", f.source)},
		{path: "page underlay", flags: fieldsOf("stamp", f.source)},
		{path: "page set-labels", lists: map[string][]string{"spec": {"1:D", "2:r"}}},
		{path: "page remove-labels"},
		{path: "encrypt"},
		{path: "decrypt"},
		{path: "remove-restrictions"},
		{path: "copy-encryption", flags: fieldsOf("source", f.source)},
		{path: "linearize"},
		{path: "attachment export", flags: fieldsOf("attachment-id", "sample")},
		{path: "attachment add", flags: fieldsOf("file", f.source)},
		{path: "attachment copy", flags: fieldsOf("source", f.source)},
		{path: "attachment remove", flags: fieldsOf("attachment-id", "sample")},
		{path: "form flatten-annotations"},
		{path: "form generate-appearances"},
		{path: "form remove"},
		{path: "metadata remove", flags: fieldsOf("xmp", "true")},
		{path: "rewrite"},
		{path: "optimize-images"},
	}
}

func TestWriteDryRuns(t *testing.T) {
	f := localFiles(t)
	sample := []string{"input.pdf", "source.pdf"}
	for _, tc := range writes(f) {
		t.Run(tc.path, func(t *testing.T) {
			call := testCall(t, tc.path, f.input, f.out)
			applyWriteCase(&call, tc)
			call.Flags["dry-run"] = "true"
			o := runTestCall(t, call)
			assertPlan(t, o, f.out)
			entries, err := os.ReadDir(filepath.Dir(f.out))
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if !slices.Equal(names, sample) {
				t.Fatalf("dry run left files %v, want %v", names, sample)
			}
			assertUnchanged(t, f.input)
		})
	}
}

func TestEveryExistingOutputRequiresConfirmation(t *testing.T) {
	f := localFiles(t)
	writeSample(t, f.out)
	for _, tc := range writes(f) {
		t.Run(tc.path, func(t *testing.T) {
			call := testCall(t, tc.path, f.input, f.out)
			applyWriteCase(&call, tc)
			assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
			assertUnchanged(t, f.out)
		})
	}
}

func TestDestructiveOptionsRequireConfirmation(t *testing.T) {
	f := localFiles(t)
	for _, tc := range []struct {
		name  string
		path  string
		args  []string
		flags map[string]string
		out   string
	}{
		{"remove labels", "page remove-labels", []string{f.input, f.out}, nil, f.out},
		{"remove restrictions", "remove-restrictions", []string{f.input, f.out}, nil, f.out},
		{"remove attachment", "attachment remove", []string{f.input, f.out}, fieldsOf("attachment-id", "sample"), f.out},
		{"replace attachment", "attachment add", []string{f.input, f.out}, map[string]string{"file": f.source, "replace-existing": "true"}, f.out},
		{"remove form", "form remove", []string{f.input, f.out}, nil, f.out},
		{"remove metadata", "metadata remove", []string{f.input, f.out}, fieldsOf("info", "true"), f.out},
		{"replace input", "rewrite", []string{f.input}, fieldsOf("replace-input", "true"), f.input},
		{"remove resources", "rewrite", []string{f.input, f.out}, fieldsOf("remove-unreferenced-resources", "yes"), f.out},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := testCall(t, tc.path, tc.args...)
			maps.Copy(call.Flags, tc.flags)
			assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
			call.Flags["dry-run"] = "true"
			plan := assertPlan(t, runTestCall(t, call), tc.out)
			checks := plan["pending_checks"].([]pendingCheck)
			hasConfirmation := slices.ContainsFunc(checks, func(check pendingCheck) bool { return check.ID == "qpdf.confirm" })
			if plan["confirmation_required"] != true || !hasConfirmation {
				t.Fatalf("dry run did not report pending confirmation: %#v", plan)
			}
			call.Flags["force"] = "true"
			forced := assertPlan(t, runTestCall(t, call), tc.out)
			if forced["confirmation_required"] != false {
				t.Fatalf("forced dry run still asks for confirmation: %#v", forced)
			}
			assertUnchanged(t, f.input)
			if _, err := os.Lstat(f.out); !os.IsNotExist(err) {
				t.Fatalf("dry run changed the output path: %v", err)
			}
		})
	}
}

func TestDerivedOutputsRequireConfirmation(t *testing.T) {
	f := localFiles(t)
	dir := filepath.Dir(f.out)
	for _, tc := range []struct {
		name, path, pattern, existing string
		flags                         map[string]string
	}{
		{"split placeholder", "page split", "part-[draft]-%d.PDF", "part-[draft]-01-02.PDF", nil},
		{"split PDF suffix", "page split", "part.PDF", "part-01.PDF", nil},
		{"split extensionless", "page split", "part", "part-03", nil},
		{"default sidecar", "json write", "document.json", "document.json-7", fieldsOf("stream-data", "file")},
		{
			"custom sidecar", "json write", "document.json", "stream-9",
			map[string]string{"stream-data": "file", "stream-prefix": filepath.Join(dir, "stream")},
		},
		{
			"attachment flag", "attachment export", "", "exported",
			map[string]string{"attachment-id": "sample", "output": filepath.Join(dir, "exported")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			existing := filepath.Join(dir, tc.existing)
			writeSample(t, existing)
			call := testCall(t, tc.path, f.input)
			if tc.pattern != "" {
				call.Args = append(call.Args, filepath.Join(dir, tc.pattern))
			}
			maps.Copy(call.Flags, tc.flags)
			assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
			assertUnchanged(t, existing)
		})
	}
}

func TestDryRunValidatesOptions(t *testing.T) {
	f := localFiles(t)
	for _, tc := range []writeCase{
		{path: "page select", lists: map[string][]string{"source-spec": {`{"file":42}`}}},
		{path: "page rotate", lists: map[string][]string{"spec": {"+45:1-2"}}},
		{path: "page set-labels", lists: map[string][]string{"spec": {"1:D", "3:D", "2:D"}}},
		{path: "attachment add", flags: map[string]string{"file": f.source, "mimetype": "foo"}},
		{path: "page split", flags: fieldsOf("pages-per-file", "0")},
		{path: "form flatten-annotations", flags: fieldsOf("mode", "maybe")},
		{path: "json write", flags: fieldsOf("stream-prefix", f.out)},
		{path: "encrypt", flags: map[string]string{"bits": "40", "use-aes": "y"}},
		{path: "metadata remove"},
		{path: "rewrite", flags: fieldsOf("compression-level", "10")},
		{path: "optimize-images", flags: fieldsOf("jpeg-quality", "101")},
		{path: "linearize", flags: fieldsOf("parser-max-errors", "-1")},
	} {
		t.Run(tc.path, func(t *testing.T) {
			call := testCall(t, tc.path, f.input, f.out)
			applyWriteCase(&call, tc)
			call.Flags["dry-run"] = "true"
			assertCore(t, runTestCall(t, call), contract.UsageInvalid, 2)
		})
	}
	if _, err := os.Lstat(f.out); !os.IsNotExist(err) {
		t.Fatalf("invalid dry run changed the output path: %v", err)
	}
}

func TestJSONWriteRejectsVersionOneSections(t *testing.T) {
	f := localFiles(t)
	for _, section := range []string{"objects", "objectinfo"} {
		t.Run(section, func(t *testing.T) {
			call := testCall(t, "json write", f.input, f.out)
			call.Lists = map[string][]string{"section": {section}}
			o := runTestCall(t, call)
			assertCore(t, o, contract.UsageInvalid, 2)
			liveEqual(t, o.Errors[0].Hint, "Use one of the section names listed by ncly describe for this command.")
		})
	}
}

func TestDryRunNeedsExistingInputFiles(t *testing.T) {
	f := localFiles(t)
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	call := testCall(t, "page select", f.out)
	call.Flags = map[string]string{"empty": "true", "dry-run": "true"}
	call.Lists = map[string][]string{"source": {filepath.Join(filepath.Dir(f.input), "missing.pdf")}}
	o := runTestCall(t, call)
	want := contract.Verdict{Exit: 2, Lead: "QPDF_FILE_NOT_FOUND"}
	if got := m.Registry().Decide(o); got != want {
		t.Fatalf("verdict = %#v, want %#v. Errors: %v", got, want, o.Errors)
	}
}

func TestInteractiveDecline(t *testing.T) {
	f := localFiles(t)
	call := testCall(t, "page remove-labels", f.input, f.out)
	call.Mode, call.JSON = contract.Interactive, false
	call.Stdin = bytes.NewBufferString("n\n")
	var prompt bytes.Buffer
	call.Stdout = &prompt
	assertCore(t, runTestCall(t, call), contract.ConfirmationRequired, 2)
	if prompt.Len() == 0 {
		t.Fatal("there was no confirmation prompt")
	}
	if _, err := os.Lstat(f.out); !os.IsNotExist(err) {
		t.Fatalf("declined operation changed the output path: %v", err)
	}
}

func TestInvalidChoiceHintHasNoTrailingWhitespace(t *testing.T) {
	f := localFiles(t)
	call := testCall(t, "encrypt", f.input, f.out)
	call.Flags["bits"] = "256"
	call.Flags["print"] = "y"
	got := runTestCall(t, call)
	assertCore(t, got, contract.UsageInvalid, 2)
	if hint := got.Errors[0].Hint; hint != "Choose one of these values for print: none low full" {
		t.Fatalf("unexpected choice hint: %q", hint)
	}
}
