package taskwarrior

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestWideChanges asks before a change reaches more tasks than the caller named.
func TestWideChanges(t *testing.T) {
	tool(t, `[ "$verb" = _ids ] && { sed -i 's/pending/deleted/' "$db"; log; exit; }
[ "$verb" = start ] && { set_all pending deleted; exit; }
[ "$verb$text" = modifywide ] && ids="$(sed 's/.*"uuid":"\([^"]*\)".*/\1/' "$db")"`)
	for name, e := range map[string]example{
		"expired":   {path: "refresh"},
		"dropped":   {path: "start", args: []string{"1"}},
		"instances": {path: "modify", args: []string{"1"}, opts: flags{"description": "wide", "recurrences": "true"}},
	} {
		dir := folder(t)
		if name == "dropped" {
			put(t, dir, "data/taskchampion.sqlite3", one)
		}
		if name == "instances" {
			put(t, dir, "data/taskchampion.sqlite3", one+two+strings.ReplaceAll(two, "2", "3"))
		}
		refuses(t, e.call(t, dir), contract.ConfirmationRequired, dir)
		call := e.call(t, dir)
		call.Flags["force"] = "true"
		if v, _ := run(t, call); v.Exit != 0 {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestSecretsStay gives no way to copy a secret of the config file into an answer or a task.
func TestSecretsStay(t *testing.T) {
	tool(t, "")
	const name = "rc.sync.encryption_secret"
	for _, e := range []example{
		{path: "calculate", args: []string{"1 + " + name}},
		{path: "get", args: []string{name}},
		{path: "export", args: []string{"project:" + name}},
		{path: "add", args: []string{"x"}, opts: flags{"project": name}},
		{path: "modify", args: []string{"1"}, opts: flags{"due": name}},
		{path: "add", args: []string{"x"}, lists: map[string][]string{"set": {"project=" + name}}},
	} {
		dir := folder(t)
		refuses(t, e.call(t, dir), invalid, dir)
	}
}

// TestAlteredText refuses a text that task would store in another form, before the real write.
func TestAlteredText(t *testing.T) {
	tool(t, `[ "$text" = 'a\ b' ] && text='a b'`)
	for _, e := range []example{
		{path: "add", args: []string{`a\ b`}},
		{path: "append", args: []string{"1"}, opts: flags{"text": `a\ b`}},
		{path: "add", args: []string{" "}},
		{path: "add", args: []string{"x"}, opts: flags{"project": "a\nb"}},
		{path: "add", args: []string{"x"}, opts: flags{"project": `a\`}},
	} {
		dir := folder(t)
		refuses(t, e.call(t, dir), invalid, dir)
	}
}

// TestOwnedSet leaves an attribute with a flag or a command of its own to that one.
func TestOwnedSet(t *testing.T) {
	tool(t, `[ "$verb" = _columns ] && { printf 'description\nproject\nstatus\nuuid\n'; exit; }`)
	for _, set := range []string{"status=deleted", "description=", "description=x", "project=Home", "uuid=1"} {
		dir := folder(t)
		refuses(t, example{path: "modify", args: []string{"1"}, lists: map[string][]string{"set": {set}}}.call(t, dir), invalid, dir)
	}
}

func TestImportIdentity(t *testing.T) {
	tool(t, "")
	const id = `"uuid":"33333333-0000-4000-8000-000000000003"`
	for _, text := range []string{`[{"description":"a","uuid":5}]`, `[{"description":"a","uuid":null}]`, `[{"description":"a",` + id + `},{"description":"b",` + id + `}]`} {
		dir := folder(t)
		put(t, dir, "t.json", text)
		refuses(t, example{path: "import", args: []string{"$D/t.json"}}.call(t, dir), client.CodeImportInvalid, dir)
	}
}

// TestRepeatedSetting reads the last line of a name, which task uses.
func TestRepeatedSetting(t *testing.T) {
	tool(t, "")
	dir := folder(t)
	put(t, dir, "rc", "foo=first\nfoo=second\n")
	call := example{path: "config set", args: []string{"foo", "first"}}.call(t, dir)
	refuses(t, call, contract.ConfirmationRequired, dir)
	call.Flags["force"] = "true"
	if v, data := run(t, call); v.Exit != 0 || data["previous"] != "second" || data["changed"] != true {
		t.Fatalf("%+v %v", v, data)
	}
}

// TestReportFilter keeps the filter of a report whole beside the filter of the caller and of the context.
func TestReportFilter(t *testing.T) {
	tool(t, `[ "$verb" = export ] && echo "$all" >> "$HOME/calls"
[ "$verb$mods" = "_get rc.report.list.filter" ] && { echo "a or b"; exit; }`)
	dir := folder(t)
	if v, _ := run(t, example{path: "report", args: []string{"list", "+shop"}}.call(t, dir)); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	calls, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "calls"))
	if err != nil || !strings.Contains(string(calls), "( a or b ) ( +shop )") {
		t.Fatalf("%s %v", calls, err)
	}
}
