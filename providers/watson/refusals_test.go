package watson

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/watson/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	type flags = map[string]string
	times := flags{"from": "2026-12-05 09:00", "to": "2026-12-05 10:30"}
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	inputs := t.TempDir()
	other := write(t, filepath.Join(inputs, "other"), three)
	junk := write(t, filepath.Join(inputs, "junk"), "[[1]]")
	twice := write(t, filepath.Join(inputs, "twice"), "["+third+","+third+"]")
	locked := write(t, filepath.Join(inputs, "locked"), three)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	asks := `echo "Project 'web' does not exist yet. Create it? [y/N]: "; echo 'Aborted!' >&2; exit 1`
	for _, tc := range []struct {
		name, path          string
		frames, state, mode string
		args                []string
		flags               flags
		lists               map[string][]string
		code                contract.Code
		exit                contract.ExitCode
	}{
		{"no folder", "watson status", two, "", "exit 9", nil, flags{"data": "/nonexistent/watson"}, nil, client.CodeFolderNotFound, usage},
		{"no parent folder", "watson start", two, "", "exit 9", []string{"web"}, flags{"data": "/nonexistent/watson"}, nil, client.CodeFolderNotFound, usage},
		{"a file as the folder", "watson log", two, "", "exit 9", nil, flags{"data": other}, nil, contract.UsageInvalid, usage},
		{"cut frames", "watson report", "[[1796115600,", "", "exit 9", nil, nil, nil, client.CodeInvalidData, usage},
		{"a frame without a stop", "watson log", `[[1796115600,null,"web","aaaa1111",[]]]`, "", "exit 9", nil, nil, nil, client.CodeInvalidData, usage},
		{"cut state", "watson start", two, `{"project"`, "exit 9", []string{"web"}, nil, nil, client.CodeInvalidData, usage},
		{"broken config", "watson start", two, "", says("Cannot parse config file: x"), []string{"web"}, nil, nil, client.CodeInvalidConfig, usage},
		{"start twice", "watson start", two, running, says("Project web is already started."), []string{"web"}, nil, nil, client.CodeTimerRunning, usage},
		{"restart twice", "watson restart", two, running, says("Project already started: web"), nil, nil, nil, client.CodeTimerRunning, usage},
		{"stop nothing", "watson stop", two, "", says("No project started."), nil, nil, nil, client.CodeNoTimer, usage},
		{"cancel nothing", "watson cancel", two, "{}", says("No project started."), nil, nil, nil, client.CodeNoTimer, usage},
		{"restart nothing", "watson restart", "[]", "", "exit 9", nil, nil, nil, client.CodeNoFrames, usage},
		{"no gap after nothing", "watson start", "", "", "exit 9", []string{"web"}, flags{"no-gap": "true"}, nil, client.CodeNoFrames, usage},
		{"start too early", "watson start", two, "", says("Task cannot start before the previous task ends."), []string{"web"}, flags{"at": "2026-12-01 01:00"}, nil, client.CodeTimeConflict, usage},
		{"stop too late", "watson stop", two, running, says("Task cannot end in the future."), nil, flags{"at": "2999-12-01 01:00"}, nil, client.CodeTimeConflict, usage},
		{"add reversed", "watson add", two, "", says("Task cannot end before it starts."), []string{"web"}, flags{"from": times["to"], "to": times["from"]}, nil, client.CodeTimeConflict, usage},
		{"no such frame", "watson remove", two, "", "exit 9", []string{"ffff"}, nil, nil, client.CodeFrameNotFound, usage},
		{"two such frames", "watson restart", two, "", "exit 9", []string{"aa"}, nil, nil, client.CodeAmbiguousID, usage},
		{"a position", "watson remove", two, "", "exit 9", []string{"-1"}, nil, nil, contract.UsageInvalid, usage},
		{"no such name", "watson rename", two, "", "exit 9", []string{"tag", "web", "x"}, nil, nil, client.CodeUnknownName, usage},
		{"same name", "watson rename", two, "", "exit 9", []string{"tag", "qa", "qa"}, nil, nil, contract.UsageInvalid, usage},
		{"merge a conflict", "watson merge", two, "", counts + " 0 1; echo 'Aborted!' >&2; exit 1", []string{other}, nil, nil, client.CodeMergeConflict, usage},
		{"merge junk", "watson merge", two, "", "exit 9", []string{junk}, nil, nil, client.CodeInvalidInput, usage},
		{"merge one ID twice", "watson merge", two, "", "exit 9", []string{twice}, nil, nil, client.CodeInvalidInput, usage},
		{"merge nothing", "watson merge", two, "", "exit 9", []string{inputs + "/none"}, nil, nil, client.CodeFileNotFound, usage},
		{"merge a locked file", "watson merge", two, "", "exit 9", []string{locked}, nil, nil, client.CodePermissionDenied, usage},
		{"merge a folder", "watson merge", two, "", "exit 9", []string{inputs}, nil, nil, contract.UsageInvalid, usage},
		{"cancel unconfirmed", "watson cancel", two, running, "exit 9", nil, nil, nil, contract.ConfirmationRequired, usage},
		{"remove unconfirmed", "watson remove", two, "", "exit 9", []string{"aaaa"}, nil, nil, contract.ConfirmationRequired, usage},
		{"join names", "watson rename", two, "", "exit 9", []string{"project", "web", "docs"}, nil, nil, contract.ConfirmationRequired, usage},
		{"new name", "watson start", two, "", asks, []string{"web"}, nil, nil, contract.ConfirmationRequired, usage},
		{"identical frame", "watson add", "[" + strings.Replace(third, "cccc", "dddd", 1) + "]", "", saves("frames", "["+strings.Replace(third, "cccc", "dddd", 1)+","+third+"]"), []string{"new"}, times, nil, contract.ConfirmationRequired, usage},
		{"a plus sign", "watson start", two, "", "exit 9", []string{"+web"}, nil, nil, contract.UsageInvalid, usage},
		{"a blank tag", "watson start", two, "", "exit 9", []string{"web"}, nil, map[string][]string{"tag": {" "}}, contract.UsageInvalid, usage},
		{"no time", "watson start", two, "", "exit 9", []string{"web"}, flags{"at": "soon"}, nil, contract.UsageInvalid, usage},
		{"no date", "watson log", two, "", "exit 9", nil, flags{"from": "2026-02-30"}, nil, contract.UsageInvalid, usage},
		{"reversed days", "watson aggregate", two, "", "echo '[]'", nil, flags{"from": "2026-12-02", "to": "2026-12-01"}, nil, contract.UsageInvalid, usage},
		{"too many days", "watson aggregate", two, "", "echo '[]'", nil, flags{"from": "2000-01-01", "to": "2026-12-01"}, nil, contract.UsageInvalid, usage},
		{"take and ignore", "watson report", two, "", "exit 9", nil, nil, map[string][]string{"tag": {"a"}, "ignore-tag": {"a"}}, contract.UsageInvalid, usage},
		{"unmatched failure", "watson stop", two, running, "echo boom >&2; exit 1", nil, nil, nil, contract.Runtime, failed},
		{"silent failure", "watson start", two, "", "exit 0", []string{"web"}, nil, nil, contract.Runtime, failed},
		{"stop lost a frame", "watson stop", two, running, saves("frames", "["+third+"]") + saves("state", "{}"), nil, nil, nil, contract.Runtime, failed},
		{"another time", "watson start", two, "", saves("state", running), []string{"web"}, flags{"at": "2026-12-05 09:00"}, nil, contract.Runtime, failed},
		{"rename did nothing", "watson rename", two, "", "exit 0", []string{"project", "web", "site"}, nil, nil, contract.Runtime, failed},
		{"remove took another", "watson remove", two, "", saves("frames", "["+first+"]"), []string{"aaaa"}, flags{"force": "true"}, nil, contract.Runtime, failed},
		{"merge drifted", "watson merge", two, "", "echo done", []string{other}, nil, nil, contract.Runtime, failed},
		{"cut answer", "watson log", two, "", "echo '[{'", nil, nil, nil, contract.Runtime, failed},
		{"empty answer", "watson report", two, "", "exit 0", nil, nil, nil, contract.Runtime, failed},
		{"no days", "watson aggregate", two, "", "echo '[]'", nil, nil, nil, contract.Runtime, failed},
		{"other projects", "watson projects", two, "", "echo web", nil, nil, nil, contract.Runtime, failed},
		{"other IDs", "watson frames", two, "", "echo aaaa111", nil, nil, nil, contract.Runtime, failed},
		{"other status", "watson status", two, running, "echo 'No project started.'", nil, nil, nil, contract.Runtime, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := folder(t, tc.frames, tc.state)
			fake(t, tc.mode)
			call := newCall(t, tc.path, dir, tc.args...)
			for key, value := range tc.flags {
				call.Flags[key] = value
			}
			call.Lists = tc.lists
			check(t, call, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
		})
	}
}

func TestMergeItself(t *testing.T) {
	dir := folder(t, two, "")
	fake(t, "exit 9")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(dir, "frames"), link); err != nil {
		t.Fatal(err)
	}
	check(t, newCall(t, "watson merge", dir, link), contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}

func TestUnknownZone(t *testing.T) {
	dir := folder(t, two, "")
	fake(t, "exit 9")
	t.Setenv("TZ", "Foo/Bar")
	check(t, newCall(t, "watson log", dir), contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage})
}
