package records

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

const header = "format_version = 1\ncontract_version = 1\nskill = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'\nselection_sha256 = 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'\n"

func progressFixture(status string) string {
	row := fmt.Sprintf("[[jobs]]\nid = 'check'\nsource = 'qpdf'\nclass = 'command'\nstatus = '%s'\n", status)
	if status == "implemented" || status == "tested" || status == "blocked" {
		row += "wave = 1\nowner = 'agent'\n"
	}
	if status == "implemented" || status == "tested" {
		row += "command = 'qpdf check'\n"
	}
	if status == "tested" {
		row += "tool_version = '12.4.2'\nevidence = 'live_test.go:14'\n"
	}
	if status == "blocked" {
		row += "last_failure = 'missing sandbox'\n"
	}
	if status == "out-of-scope" {
		row += "reason = 'tool-upkeep'\n"
	}
	return header + row
}

func TestReadableStatuses(t *testing.T) {
	_, inline := DecodeProgress("progress.toml", []byte(header+"jobs=[{id='check',source='qpdf',class='command',status='missing'}]"))
	if len(inline) != 0 {
		t.Fatalf("valid inline tables: %#v", inline)
	}
	for _, status := range []string{"missing", "implemented", "tested", "blocked", "out-of-scope"} {
		t.Run(status, func(t *testing.T) {
			got, diagnostics := DecodeProgress("progress.toml", []byte(progressFixture(status)))
			if len(diagnostics) != 0 || len(got.Jobs) != 1 || got.Jobs[0].Status != status {
				t.Fatalf("status %s: %#v, diagnostics %#v", status, got, diagnostics)
			}
			if status == "missing" && got.Jobs[0].Wave != 0 {
				t.Fatal("missing job acquired a wave")
			}
		})
	}
	_, diagnostics := DecodeProgress("progress.toml", []byte(progressFixture("blocked")+"gap = 'out-of-credit'\n"))
	if len(diagnostics) != 0 {
		t.Fatalf("justified credit block: %#v", diagnostics)
	}
	interactive := strings.Replace(progressFixture("out-of-scope"), "reason = 'tool-upkeep'", "reason = 'interactive'", 1) + "gap = 'prompt'\n"
	if _, ds := DecodeProgress("progress.toml", []byte(interactive)); len(ds) != 0 {
		t.Fatalf("interactive exclusion: %#v", ds)
	}
	human := strings.Replace(progressFixture("out-of-scope"), "reason = 'tool-upkeep'", "reason = 'excluded-by-human'", 1) + "quote = 'Exclude this job'\n"
	if _, ds := DecodeProgress("progress.toml", []byte(human)); len(ds) != 0 {
		t.Fatalf("human exclusion: %#v", ds)
	}
}

func TestInvalidJobFields(t *testing.T) {
	tested := progressFixture("tested")
	cases := []struct{ name, data, field, job string }{
		{"tested-reason", tested + "reason = 'invented'\n", "jobs[0].reason", "check"},
		{"tested-interactive", tested + "reason = 'interactive'\n", "jobs[0].reason", "check"},
		{"tested-quote", tested + "quote = 'Exclude this job'\n", "jobs[0].quote", "check"},
		{"orphan-quote", progressFixture("out-of-scope") + "quote = 'Unrelated words'\n", "jobs[0].quote", "check"},
		{"scalar-inline-table", header + "jobs=[1]", "jobs[0]", ""},
		{"unknown", tested + "surprise = true\n", "jobs[0].surprise", "check"},
		{"uppercase", strings.Replace(tested, "id = 'check'", "id = 'Check'", 1), "jobs[0].id", "Check"},
		{"numeric-owner", strings.Replace(tested, "owner = 'agent'", "owner = 7", 1), "jobs[0].owner", "check"},
		{"no-command", strings.Replace(tested, "command = 'qpdf check'\n", "", 1), "jobs[0].command", "check"},
		{"no-cause", strings.Replace(progressFixture("blocked"), "last_failure = 'missing sandbox'\n", "", 1), "jobs[0].last_failure", "check"},
		{"invented-gap", progressFixture("blocked") + "gap = 'invented'\n", "jobs[0].gap", "check"},
		{"tested-prompt", tested + "gap = 'prompt'\n", "jobs[0].gap", "check"},
		{"flags-type", tested + "flags = [1]\n", "jobs[0].flags", "check"},
		{"zero-wave", strings.Replace(tested, "wave = 1", "wave = 0", 1), "jobs[0].wave", "check"},
	}
	for _, status := range []string{"missing", "implemented", "blocked"} {
		for _, field := range []string{"reason", "quote"} {
			cases = append(cases, struct{ name, data, field, job string }{status + "-" + field, progressFixture(status) + field + " = 'unused'\n", "jobs[0]." + field, "check"})
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, diagnostics := DecodeProgress("progress.toml", []byte(tc.data))
			for _, d := range diagnostics {
				if d.File == "progress.toml" && d.Field == tc.field && d.Job == tc.job && d.Message != "" {
					return
				}
			}
			t.Fatalf("want file/field/job diagnostic for %s: %#v", tc.field, diagnostics)
		})
	}
}

func TestSelectionWaveIdentity(t *testing.T) {
	data := "format_version = 1\ncontract_version = 1\ninventory_sha256 = '" + strings.Repeat("a", 64) + "'\nrequest = 'all'\n"
	wave := "[[waves]]\nid = 1\nchosen = 'all'\nselected = ['check']\n"
	for _, tc := range []struct{ selected, job string }{{"['Check']", "Check"}, {"['check','check']", "check"}} {
		_, ds := DecodeSelection("selection.toml", []byte(data+strings.Replace(wave, "['check']", tc.selected, 1)))
		if len(ds) != 1 || ds[0].Field != "waves[0].selected" || ds[0].Job != tc.job {
			t.Fatalf("selected identity %s: %#v", tc.selected, ds)
		}
	}
	selection, diagnostics := DecodeSelection("selection.toml", []byte(data+wave))
	if len(diagnostics) != 0 || len(selection.Waves) != 1 || selection.Request != "all" {
		t.Fatalf("valid selection: %#v, %#v", selection, diagnostics)
	}
	later := "[[waves]]\nid = 2\nchosen = 'later decision'\nselected = ['other']\n"
	if _, ds := DecodeSelection("selection.toml", []byte(data+later+wave)); len(ds) != 0 {
		t.Fatalf("reordered waves: %#v", ds)
	}
	wrong := strings.Replace(wave, "chosen = 'all'", "chosen = 'wrong request'", 1)
	if _, ds := DecodeSelection("selection.toml", []byte(data+strings.Replace(later, "later decision", "all", 1)+wrong)); len(ds) != 1 || ds[0].Field != "waves[1].chosen" {
		t.Fatalf("earliest decision: %#v", ds)
	}
	_, diagnostics = DecodeSelection("selection.toml", []byte(data+wave+wave))
	for _, d := range diagnostics {
		if d.File == "selection.toml" && d.Field == "waves[1].id" && strings.Contains(d.Message, "duplicate") {
			return
		}
	}
	t.Fatalf("duplicate wave: %#v", diagnostics)
}

func TestGapVocabularyMatchesContract(t *testing.T) {
	data, err := os.ReadFile("../../../../.agents/skills/distill-a-provider/gaps.md")
	if err != nil {
		t.Fatal(err)
	}
	var documented []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "| `"); ok {
			documented = append(documented, strings.SplitN(rest, "`", 2)[0])
		}
	}
	if !slices.Equal(documented, gapNames) {
		t.Fatalf("gap vocabulary drift: contract %v, validator %v", documented, gapNames)
	}
}
