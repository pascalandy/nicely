package organize

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestMixedGhostKeepsCompletedRename(t *testing.T) {
	for _, tc := range []struct{ name, sender string }{
		{"missing-file", `"sender":"copy",`},
		{"wrong-case", `"sender":"Copy",`},
		{"wrong-action", `"sender":"move",`},
		{"missing-sender", ""},
		{"conflict-only", `"sender":"conflict",`},
	} {
		t.Run(tc.name, func(t *testing.T) { checkMixedGhost(t, tc.sender) })
	}
}

func checkMixedGhost(t *testing.T, sender string) {
	t.Helper()
	script := `case "$1" in
check) echo 'No problems found in rules.yaml' ;;
run)
  /bin/mv inbox/b.csv inbox/r.csv || exit 9
  for s in inbox/.ncly-organize-*; do stage="$(cd "$s" && pwd)"; break; done
  printf '{"type":"START","simulate":false}\n'
  printf '{"type":"MSG","sender":"rename","path":"b.csv","msg":"Renaming to r.csv","rule_nr":0}\n'
  printf '{"type":"MSG",` + sender + `"path":"a.txt","msg":"Copy to %s/dest.txt","rule_nr":1}\n' "$stage"
  printf '{"type":"REPORT","success_count":2,"error_count":0}\n' ;;
*) exit 9 ;;
esac`
	c, registry, _ := setup(t, script)
	const rules = "rules: [{locations: [.], filters: [{extension: csv}], actions: [{rename: r.csv}]}, {locations: [.], filters: [{extension: txt}], actions: [{copy: dest.txt}]}]"
	for name, data := range map[string]string{"inbox/b.csv": "beta", "rules.yaml": rules} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c.Flags["force"] = "true"
	out := handle(t.Context(), c)
	ans := registry.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
	var stdout, stderr bytes.Buffer
	if err := ans.WriteJSON(&stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	assertUnchanged(t, "inbox/r.csv", "beta")
	assertUnchanged(t, "inbox/a.txt", "alpha")
	assertNoStagingDir(t, "inbox")
	for _, path := range []string{"inbox/b.csv", "inbox/dest.txt"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	var body struct {
		Count   int
		Results []struct {
			OK            bool
			Path, Message string
			Errors        []contract.Problem
		}
	}
	if err := json.Unmarshal(stderr.Bytes(), &body); err != nil {
		t.Log(stdout.String())
		t.Fatal(err)
	}
	if ans.Exit != contract.ExitRuntime || stdout.Len() != 0 || body.Count != 1 || len(body.Results) != 2 || strings.Contains(stderr.String(), ".ncly-organize-") || strings.Contains(stderr.String(), "Copy to ") {
		t.Fatal(stderr.String())
	}
	done, failed := body.Results[0], body.Results[1]
	if !done.OK || done.Path != "b.csv" || done.Message != "Renaming to r.csv" || failed.OK || failed.Path != "a.txt" || len(failed.Errors) != 1 || failed.Errors[0].Code != contract.Runtime {
		t.Fatal(stderr.String())
	}
}
