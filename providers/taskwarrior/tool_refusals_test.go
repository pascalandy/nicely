package taskwarrior

import (
	"testing"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestToolRefusals gives each message of sources/task-refusal-runs.txt, and each answer whose shape drifted.
// The fake reads its answer from the file say of the data folder, so the cases run together.
func TestToolRefusals(t *testing.T) {
	tool(t, `if [ -f "${TASKRC%/*}/say" ]; then . "${TASKRC%/*}/say"; fi`)
	on := func(verb, script string) string { return `case "$verb" in ` + verb + `) ` + script + `;; esac` }
	says := func(line string, code int) string {
		return `say "` + line + `" ` + string(rune('0'+code))
	}
	value, state, data := client.CodeValueInvalid, client.CodeStateConflict, client.CodeDataInvalid
	expression := client.CodeExpressionInvalid
	add, start := example{path: "add", args: []string{"x"}}, example{path: "start", args: []string{"x"}}
	for name, tc := range map[string]struct {
		example
		script string
		code   contract.Code
	}{
		"no config":        {example{path: "calculate", args: []string{"1"}}, says("Cannot proceed without rc file.", 2), client.CodeConfigNotFound},
		"no database":      {example{path: "count"}, on("count", says("unable to open database file: x/y: Error code 14: unable to open database file", 2)), client.CodeDataNotFound},
		"damaged":          {example{path: "export"}, on("export", says("Setting journal_mode=WAL: file is not a database: Error code 26: file is not a database", 2)), data},
		"locked":           {start, on("start", says("x: Error code 5: database is locked", 2)), client.CodeDataLocked},
		"read-only":        {start, on("start", says("x: Error code 1544: attempt to write a readonly database", 2)), client.CodePermissionDenied},
		"no expression":    {example{path: "count", args: []string{"x"}}, on("count", says("The expression could not be evaluated.", 2)), expression},
		"parentheses":      {example{path: "context define", args: []string{"a", "(("}}, on("export", says("Mismatched parentheses in expression", 2)), expression},
		"empty expression": {example{path: "export", args: []string{"x"}}, on("export", says("No expression to evaluate.", 2)), expression},
		"zero":             {example{path: "calculate", args: []string{"1/0"}}, on("calc", says("Cannot divide by zero", 2)), expression},
		"reference":        {example{path: "get", args: []string{"a.b"}}, `case "$mods" in *a.b*) ` + says("'a.b' is not a DOM reference.", 2) + `;; esac`, expression},
		"date":             {add, on("add", says("'z' is not a valid date in the 'Y-M-D' format.", 2)), value},
		"attribute":        {add, on("add", says("The 'priority' attribute does not allow a value of 'Z'.", 2)), value},
		"number":           {add, on("add", says("The value 'z' is not a valid numeric value.", 2)), value},
		"duration":         {add, on("add", says("The duration value 'z' is not supported.", 2)), value},
		"status":           {add, on("add", says("The status 'z' is not valid.", 2)), value},
		"recurrence":       {add, on("add", says("A recurring task must also have a 'due' date.", 2)), value},
		"virtual tag":      {add, on("add", says("Virtual tags (including 'PENDING') are reserved and may not be added or removed.", 2)), value},
		"dependency":       {add, on("add", says("Could not create a dependency on task 99 - not found.", 2)), value},
		"UUID":             {example{path: "import", args: []string{"$D/t.json"}}, on("import", says("Not a valid UUID 'z'.", 2)), value},
		"color":            {example{path: "colors", opts: flags{"sample": "zork"}}, on("colors", says("The color 'zork' is not recognized.", 2)), value},
		"started":          {start, on("start", says("Task 1 'x' already started.", 1)), state},
		"stopped":          {example{path: "stop", args: []string{"x"}}, on("stop", says("Task 1 'x' not started.", 1)), state},
		"finished":         {example{path: "done", args: []string{"x"}}, on("done", says("Task 1 'x' is neither pending nor waiting.", 1)), state},
		"deleted":          {example{path: "delete", args: []string{"x"}, opts: yes}, on("delete", says("Task 1 'x' is not deletable.", 1)), state},
		"template":         {example{path: "purge", args: []string{"x"}, opts: yes}, on("purge", says("Task 'x' is a recurrence template. Its child task 7 must be deleted before it can be purged.", 2)), state},
		"no note":          {example{path: "denotate", args: []string{"x"}, opts: flags{"text": "x", "force": "true"}}, on("denotate", says("The specified task has no annotations that can be deleted.", 2)), state},
		"old format":       {example{path: "import-v2"}, on("import-v2", says("Record not recognized as format 4. in x at line 1", 2)), client.CodeImportInvalid},
		"sync key":         {example{path: "sync", opts: flags{"folder": "$D/shared"}}, on("sync", says("sync.encryption_secret is required", 2)), client.CodeSyncNotConfigured},
		"sync empty":       {example{path: "sync", opts: flags{"folder": "$D/shared"}}, on("sync", says("No sync.* settings are configured. See task-sync(5).", 2)), client.CodeSyncNotConfigured},
		"sync git":         {example{path: "sync", opts: flags{"folder": "$D/shared"}}, on("sync", says("Server Error: git clone x y failed", 2)), client.CodeSyncFailed},
		"sync leftover":    {example{path: "sync", opts: flags{"folder": "$D/shared"}}, on("sync", "exit 0"), client.CodeSyncFailed},
		"unknown message":  {example{path: "count"}, on("count", says("odd", 2)), contract.Runtime},
		"quoted message":   {example{path: "count"}, on("count", says("odd: No expression to evaluate.", 2)), contract.Runtime},
		"silent failure":   {start, on("start", "exit 1"), contract.Runtime},
		"nothing added":    {add, on("add", "exit 0"), contract.Runtime},
		"no count":         {example{path: "count"}, on("count", "echo x; exit 0"), contract.Runtime},
		"no IDs":           {example{path: "ids"}, on("ids", "echo 3-1; exit 0"), contract.Runtime},
		"no UUID":          {example{path: "uuids"}, on("uuids", "echo x; exit 0"), contract.Runtime},
		"cut export":       {example{path: "export"}, on("export", `echo '[{"id":1'; exit 0`), contract.Runtime},
		"task without ID":  {example{path: "export"}, on("export", `echo '[{"id":1}]'; exit 0`), contract.Runtime},
		"cut projects":     {example{path: "projects"}, on("projects", "echo x; exit 0"), contract.Runtime},
		"cut tags":         {example{path: "tags"}, on("tags", "printf 'Tag Count\nx\n'; exit 0"), contract.Runtime},
		"cut stats":        {example{path: "stats"}, on("stats", "echo 'Pending  1'; exit 0"), contract.Runtime},
		"cut history":      {example{path: "history"}, on("history.monthly", "printf 'Year\n2026 X 1 1 1 1\n'; exit 0"), contract.Runtime},
		"cut bars":         {example{path: "history-chart"}, on("ghistory.monthly", "echo x; exit 0"), contract.Runtime},
		"cut burndown":     {example{path: "burndown"}, on("burndown.monthly", "echo x; exit 0"), contract.Runtime},
		"cut calendar":     {example{path: "calendar"}, on("calendar", "echo x; exit 0"), contract.Runtime},
		"cut settings":     {example{path: "config list"}, on("_show", "echo x; exit 0"), contract.Runtime},
		"cut reports":      {example{path: "reports"}, on("reports", "echo x; exit 0"), contract.Runtime},
		"cut columns":      {example{path: "columns"}, on("columns", "echo Columns; exit 0"), contract.Runtime},
		"cut UDAs":         {example{path: "udas"}, on("udas", "echo x; exit 0"), contract.Runtime},
		"cut colors":       {example{path: "colors"}, on("colors", "echo x; exit 0"), contract.Runtime},
		"cut scan":         {example{path: "check"}, on("diagnostics", "echo x; exit 0"), contract.Runtime},
		"unsaved setting":  {example{path: "config set", args: []string{"new", "1"}}, on("config", "exit 0"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := folder(t)
			put(t, dir, "say", tc.script+"\n")
			if tc.code == "" {
				// Only a real write can find that task saved nothing.
				if v, _ := run(t, tc.call(t, dir)); v != exit(contract.Runtime) {
					t.Errorf("%+v", v)
				}
				return
			}
			refuses(t, tc.call(t, dir), tc.code, dir)
		})
	}
}
