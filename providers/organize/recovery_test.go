package organize

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestIndependentRenameAfterCopy(t *testing.T) {
	const script = `case "$1" in
check) echo 'No problems found in rules.yaml' ;;
run)
  for s in inbox/.ncly-organize-*; do stage="$(cd "$s" && pwd)"; break; done
  /bin/cp inbox/a.txt "$stage/dest.txt" || exit 8
  /bin/mv inbox/b.csv inbox/r.csv || exit 9
  printf '{"type":"START","simulate":false}\n'
  printf '{"type":"MSG","sender":"copy","path":"a.txt","msg":"Copy to %s/dest.txt","rule_nr":0}\n' "$stage"
  printf '{"type":"MSG","sender":"rename","path":"b.csv","msg":"Renaming to r.csv","rule_nr":1}\n'
  printf '{"type":"REPORT","success_count":2,"error_count":0}\n' ;;
*) exit 9 ;;
esac`
	const rules = "rules: [{locations: [.], filters: [{extension: txt}], actions: [{copy: dest.txt}]}, {locations: [.], filters: [{extension: csv}], actions: [{rename: r.csv}]}]"
	for _, tc := range []struct{ name, script string }{
		{"invalid-sender", strings.Replace(script, `"sender":"copy"`, `"sender":"Copy"`, 1)},
		{"stderr", strings.Replace(script, "run)", "run) echo warn >&2", 1)},
		{"newline", strings.Replace(script, "run)", "run) echo >&2", 1)},
		{"exit-one", strings.Replace(script, `' ;;`+"\n*)", `'; exit 1 ;;`+"\n*)", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, registry, _ := setup(t, tc.script)
			for name, data := range map[string]string{"inbox/b.csv": "beta", "rules.yaml": rules} {
				if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c.Flags["force"] = "true"
			var human, stdout, stderr bytes.Buffer
			c.JSON = false
			c.Stdout = &human
			out := handle(t.Context(), c)
			ans := registry.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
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
				Lines   []string
				Results []struct {
					OK            bool
					Path, Message string
					Errors        []contract.Problem
				}
			}
			if err := json.Unmarshal(stderr.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if ans.Lead != contract.Runtime || ans.Exit != contract.ExitRuntime || stdout.Len()+human.Len() != 0 || body.Count != 1 || len(body.Results) != 2 || len(body.Lines) != 2 || strings.Contains(stderr.String(), ".ncly-organize-") || strings.Contains(stderr.String(), "Copy to ") {
				t.Fatal(stderr.String())
			}
			failed, done := body.Results[0], body.Results[1]
			if !done.OK || done.Path != "b.csv" || done.Message != "Renaming to r.csv" || failed.OK || failed.Path != "a.txt" || len(failed.Errors) != 1 || failed.Errors[0].Code != contract.Runtime {
				t.Fatal(stderr.String())
			}
		})
	}
}
