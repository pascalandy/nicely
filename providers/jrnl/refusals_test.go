package jrnl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/jrnl/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	dir, config := diary(t)
	at := func(name string) string { return filepath.Join(dir, name) }
	kept := write(t, at("kept.md"), "kept\n")
	other := write(t, at("other.txt"), "[2026-01-03 09:00] B\n")
	blank := write(t, at("blank.txt"), "\n")
	old := write(t, at("old.yaml"), `{"journals": {"default": "journal.txt"}}`)
	bare := write(t, at("bare.yaml"), "timeformat: x\n")
	locked := write(t, filepath.Join(t.TempDir(), "locked.txt"), oneText)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	readOnly := write(t, filepath.Join(t.TempDir(), "readonly.txt"), oneText)
	if err := os.Chmod(readOnly, 0o444); err != nil { //nolint:gosec // The test needs a file that nobody can change.
		t.Fatal(err)
	}
	huge := write(t, filepath.Join(t.TempDir(), "huge.txt"), "")
	if err := os.Truncate(huge, 64_000_001); err != nil {
		t.Fatal(err)
	}
	far := write(t, filepath.Join(t.TempDir(), "far.yaml"), "journals: {huge: "+huge+", readonly: "+readOnly+"}\n")
	one := answer(oneEntry)
	both := answer(oneEntry, newEntry)
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	type flags = map[string]string
	for _, tc := range []struct {
		name, path          string
		before, after, mode string
		args                []string
		flags               flags
		lists               map[string][]string
		code                contract.Code
		exit                contract.ExitCode
	}{
		{"missing config", "jrnl add", one, both, saves, []string{"B"}, flags{"config": at("absent")}, nil, client.CodeFileNotFound, usage},
		{"old config", "jrnl add", one, both, saves, []string{"B"}, flags{"config": old}, nil, client.CodeInvalidConfig, usage},
		{"config without journals", "jrnl list", one, both, saves, nil, flags{"config": bare}, nil, client.CodeInvalidConfig, usage},
		{"unknown journal", "jrnl add", one, both, saves, []string{"B"}, flags{"journal": "nope"}, nil, client.CodeUnknownJournal, usage},
		{"encrypted", "jrnl search", one, both, saves, nil, flags{"journal": "secret"}, nil, client.CodeUnsupportedJournal, usage},
		{"folder journal", "jrnl add", one, both, saves, []string{"B"}, flags{"journal": "folder"}, nil, client.CodeUnsupportedJournal, usage},
		{"other text", "jrnl add", one, both, saves, []string{"B"}, flags{"journal": "notes"}, nil, client.CodeInvalidJournal, usage},
		{"not utf-8", "jrnl tags", one, both, saves, nil, flags{"journal": "latin"}, nil, client.CodeInvalidJournal, usage},
		{"missing journal", "jrnl search", one, both, saves, nil, flags{"journal": "new"}, nil, client.CodeFileNotFound, usage},
		{"text before the first entry", "jrnl search", answer(strings.Replace(probe, `"body":""`, `"body":"[bad] A"`, 1), oneEntry), both, saves, nil, nil, nil, client.CodeInvalidJournal, usage},
		{"add below text before the first entry", "jrnl add", answer(strings.Replace(probe, `"body":""`, `"body":"[bad] A"`, 1), oneEntry), both, saves, []string{"B"}, nil, nil, client.CodeInvalidJournal, usage},
		{"Day One journal", "jrnl search", one, both, saves, nil, flags{"journal": "dayone"}, nil, client.CodeUnsupportedJournal, usage},
		{"journal in no folder", "jrnl add", one, both, saves, []string{"B"}, flags{"journal": "lost"}, nil, contract.UsageInvalid, usage},
		{"journal behind a dead link", "jrnl add", one, both, saves, []string{"B"}, flags{"journal": "dangling"}, nil, contract.UsageInvalid, usage},
		{"read-only journal", "jrnl add", one, both, saves, []string{"B"}, flags{"config": far, "journal": "readonly"}, nil, client.CodePermissionDenied, usage},
		{"import to a read-only journal", "jrnl import", one, both, saves, []string{other}, flags{"config": far, "journal": "readonly"}, nil, client.CodePermissionDenied, usage},
		{"huge journal", "jrnl search", one, both, saves, nil, flags{"config": far, "journal": "huge"}, nil, contract.UsageInvalid, usage},
		{"huge input", "jrnl import", one, both, saves, []string{huge}, nil, nil, contract.UsageInvalid, usage},
		{"huge text", "jrnl add", one, both, saves, []string{strings.Repeat("x", 100_001)}, nil, nil, contract.UsageInvalid, usage},
		{"date read as a year", "jrnl add", one, answer(oneEntry, strings.Replace(newEntry, "2026-01-03", "0012-01-01", 1)), saves, []string{"B"}, flags{"date": "12"}, nil, client.CodeDateNotRead, usage},
		{"split nothing", "jrnl split", answer(), one, "exit 9", []string{dir}, flags{"config": config, "journal": "empty"}, nil, client.CodeNoEntries, usage},
		{"blank text", "jrnl add", one, both, saves, []string{" "}, nil, nil, contract.UsageInvalid, usage},
		{"date with a colon", "jrnl add", one, both, saves, []string{"B"}, flags{"date": "a: b"}, nil, contract.UsageInvalid, usage},
		{"date not read", "jrnl add", one, answer(oneEntry, `{"title":"someday: B","body":"","date":"2026-01-03","time":"09:00","tags":[],"starred":false}`), saves, []string{"B"}, flags{"date": "someday"}, nil, client.CodeDateNotRead, usage},
		{"text changed", "jrnl add", one, both, saves, []string{"C"}, nil, nil, client.CodeTextChanged, usage},
		{"nothing added", "jrnl add", one, one, saves, []string{"B"}, nil, nil, client.CodeTextChanged, usage},
		{"entry lost", "jrnl add", one, answer(newEntry), saves, []string{"B"}, nil, nil, client.CodeUnsafeRewrite, usage},
		{"drifted answer", "jrnl add", `{"entries":[{"title":"A"}]}`, both, saves, []string{"B"}, nil, nil, contract.Runtime, failed},
		{"cut answer", "jrnl search", `{"entries":[`, both, saves, nil, nil, nil, contract.Runtime, failed},
		{"silent failure", "jrnl search", "", "", saves, nil, nil, nil, contract.Runtime, failed},
		{"unmatched exit", "jrnl add", one, both, "echo boom >&2; exit 1", []string{"B"}, nil, nil, contract.Runtime, failed},
		{"import missing", "jrnl import", one, both, saves, []string{at("absent")}, nil, nil, client.CodeFileNotFound, usage},
		{"import locked", "jrnl import", one, both, saves, []string{locked}, nil, nil, client.CodePermissionDenied, usage},
		{"import other text", "jrnl import", one, both, saves, []string{at("notes.txt")}, nil, nil, client.CodeInvalidJournal, usage},
		{"import the journal", "jrnl import", one, both, saves, []string{at("journal.txt")}, nil, nil, contract.UsageInvalid, usage},
		{"import lost", "jrnl import", one, one, saves, []string{other}, nil, nil, client.CodeUnsafeRewrite, usage},
		{"import duplicates", "jrnl import", answer(oneEntry, oneEntry), both, saves, []string{other}, nil, nil, contract.ConfirmationRequired, usage},
		{"export occupied", "jrnl export", one, one, "exit 9", []string{kept}, nil, nil, contract.ConfirmationRequired, usage},
		{"export over the config", "jrnl export", one, one, "exit 9", []string{config}, flags{"force": "true"}, nil, contract.UsageInvalid, usage},
		{"export to no folder", "jrnl export", one, one, "exit 9", []string{at("none/out.md")}, nil, nil, contract.UsageInvalid, usage},
		{"export nothing", "jrnl export", answer(), one, "exit 9", []string{at("out.md")}, flags{"config": config, "journal": "empty"}, nil, client.CodeNoEntries, usage},
		{"export a star as XML", "jrnl export", answer(starred), one, "exit 9", []string{at("out.xml")}, flags{"format": "xml"}, nil, client.CodeStarredXML, usage},
		{"export cut short", "jrnl export", one, one, `echo '# 2026 A' > "$last"`, []string{at("out.md")}, nil, nil, contract.Runtime, failed},
		{"export without a file", "jrnl export", one, one, "exit 0", []string{at("out.md")}, nil, nil, contract.Runtime, failed},
		{"split lost a line", "jrnl split", one, one, `echo '# 2026 A' > "$last/2026-01-02_a.md"`, []string{dir}, nil, nil, client.CodeLossyFormat, usage},
		{"split lost a file", "jrnl split", one, one, "exit 0", []string{dir}, nil, nil, client.CodeLossyFormat, usage},
		{"split without a folder", "jrnl split", one, one, "exit 0", []string{at("none")}, nil, nil, contract.UsageInvalid, usage},
		{"drifted tags", "jrnl tags", one, one, "echo drift", nil, nil, nil, contract.Runtime, failed},
		{"wrong dates", "jrnl dates", one, one, "echo '2026-01-02, 7'", nil, nil, nil, contract.Runtime, failed},
		{"drifted list", "jrnl list", one, one, "echo '{\"journals\":{}}'", nil, nil, nil, contract.Runtime, failed},
		{"unreadable date", "jrnl search", one, one, "exit 9", nil, flags{"from": "garbage"}, nil, contract.UsageInvalid, usage},
		{"February 30", "jrnl search", one, one, "exit 9", nil, flags{"month": "2", "day": "30"}, nil, contract.UsageInvalid, usage},
		{"limit 0", "jrnl search", one, one, "exit 9", nil, flags{"limit": "0"}, nil, contract.UsageInvalid, usage},
		{"tag without its character", "jrnl search", one, one, "exit 9", nil, nil, map[string][]string{"tag": {"home"}}, contract.UsageInvalid, usage},
		{"filter inside a text", "jrnl search", one, one, "exit 9", nil, nil, map[string][]string{"contains": {"x-not-starred"}}, contract.UsageInvalid, usage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.before, tc.after, tc.mode)
			set := flags{"config": config}
			for name, value := range tc.flags {
				set[name] = value
			}
			if set["journal"] == "empty" {
				set["config"] = write(t, filepath.Join(t.TempDir(), "empty.yaml"), "journals: {empty: "+blank+"}\n")
			}
			call := provider.Call{Path: tc.path, Args: tc.args, Flags: set, Lists: tc.lists, Printer: testPrinter(t)}
			check(t, call, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
		})
	}
}
