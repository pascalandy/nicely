package organize

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestMultiTagsRun(t *testing.T) {
	const script = `case "$1" in
check) echo 'No problems found in rules.yaml' ;;
run)
  if [ "$6" != "--tags" ] || [ "$7" != "red,blue" ]; then exit 88; fi
  /bin/mv inbox/a.txt inbox/new.txt
  /bin/mv inbox/b.csv inbox/new.csv
  printf '{"type":"START","simulate":false}\n'
  printf '{"type":"MSG","rule_nr":0,"level":"info","path":"a.txt","sender":"rename","msg":"Renaming to new.txt"}\n'
  printf '{"type":"MSG","rule_nr":1,"level":"info","path":"b.csv","sender":"rename","msg":"Renaming to new.csv"}\n'
  printf '{"type":"REPORT","success_count":2,"error_count":0}\n' ;;
*) exit 9 ;;
esac`
	c, registry, _ := setup(t, script)
	if err := os.WriteFile("inbox/b.csv", []byte("beta"), 0o600); err != nil {
		t.Fatal(err)
	}
	const rules = "rules:\n  - locations: [.]\n    tags: [red]\n    filters: [{extension: txt}]\n    actions: [{rename: new.txt}]\n  - locations: [.]\n    tags: [blue]\n    filters: [{extension: csv}]\n    actions: [{rename: new.csv}]\n"
	if err := os.WriteFile("rules.yaml", []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"force": "true", "tags": "red,blue"}
	out := handle(t.Context(), c)
	ans := registry.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
	if ans.Verdict != (contract.Verdict{Exit: contract.ExitOK}) {
		t.Fatalf("multi-tags verdict = %+v, want exit 0", ans.Verdict)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := ans.WriteJSON(&stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := contract.CheckAnswer(m, contract.ResultBatch, contract.Reply{Exit: int(ans.Exit), Stdout: stdout.Bytes()}); err != nil {
		t.Fatalf("CheckAnswer failed: %v", err)
	}
	assertUnchanged(t, "inbox/new.txt", "alpha")
	assertUnchanged(t, "inbox/new.csv", "beta")
	if _, err := os.Stat("inbox/a.txt"); !os.IsNotExist(err) {
		t.Fatalf("inbox/a.txt still exists")
	}
	if _, err := os.Stat("inbox/b.csv"); !os.IsNotExist(err) {
		t.Fatalf("inbox/b.csv still exists")
	}
}

func TestPartialBatchRun(t *testing.T) {
	t.Run("exit", func(t *testing.T) { testPartialBatch(t, "exit 1") })
	t.Run("normal", func(t *testing.T) { testPartialBatch(t, "") })
	t.Run("warning", func(t *testing.T) { testPartialBatch(t, "echo warn >&2") })
}

func testPartialBatch(t *testing.T, after string) {
	t.Helper()
	script := `case "$1" in
check) echo 'No problems found in rules.yaml' ;;
run)
  /bin/mv inbox/a.txt inbox/new.txt
  printf '{"type":"START","simulate":false}\n'
  printf '{"type":"MSG","rule_nr":0,"level":"info","path":"a.txt","basedir":".","sender":"rename","msg":"Renaming to new.txt"}\n'
  printf '{"type":"MSG","rule_nr":1,"level":"error","path":"b.csv","basedir":".","sender":"move","msg":"[Errno 17] File exists: new.txt"}\n'
  printf '{"type":"REPORT","success_count":1,"error_count":1}\n' ;;
*) exit 9 ;;
esac`
	if after != "" {
		script = strings.Replace(script, "' ;;\n*)", "'; "+after+" ;;\n*)", 1)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	cmd, ok := m.Command("organize run")
	if !ok {
		t.Fatal("missing organize run command")
	}
	compiled, err := contract.Compile(contract.AnswerSchema(contract.ResultBatch, cmd.Result.Schema))
	if err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}

	for _, jsonMode := range []bool{true, false} {
		t.Run("json="+map[bool]string{true: "true", false: "false"}[jsonMode], func(t *testing.T) {
			c, registry, _ := setup(t, script)
			if err := os.WriteFile("inbox/b.csv", []byte("beta"), 0o600); err != nil {
				t.Fatal(err)
			}
			const rules = "rules:\n  - locations: [.]\n    filters: [{extension: txt}]\n    actions: [{rename: new.txt}]\n  - locations: [.]\n    filters: [{extension: csv}]\n    actions: [{move: new.txt/out.csv}]\n"
			if err := os.WriteFile("rules.yaml", []byte(rules), 0o600); err != nil {
				t.Fatal(err)
			}
			var humanOut bytes.Buffer
			c.JSON = jsonMode
			c.Stdout = &humanOut
			c.Flags = map[string]string{"force": "true"}

			out := handle(t.Context(), c)
			ans := registry.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
			if ans.Verdict != want {
				t.Fatalf("verdict = %+v, want %+v", ans.Verdict, want)
			}
			if humanOut.Len() != 0 {
				t.Fatalf("stdout = %q, want empty on partial failure", humanOut.String())
			}
			assertUnchanged(t, "inbox/new.txt", "alpha")
			assertUnchanged(t, "inbox/b.csv", "beta")
			if _, err := os.Stat("inbox/a.txt"); !os.IsNotExist(err) {
				t.Fatalf("inbox/a.txt still exists")
			}

			var jOut, jErr bytes.Buffer
			if err := ans.WriteJSON(&jOut, &jErr); err != nil {
				t.Fatal(err)
			}
			if jOut.Len() != 0 {
				t.Fatalf("JSON stdout = %q, want empty", jOut.String())
			}
			raw := bytes.TrimSpace(jErr.Bytes())
			if _, err := contract.CheckAnswer(m, contract.ResultBatch, contract.Reply{Exit: int(ans.Exit), Stdout: jOut.Bytes(), Last: raw}); err != nil {
				t.Fatalf("CheckAnswer failed: %v", err)
			}
			if err := compiled.Validate(raw); err != nil {
				t.Fatalf("schema validation failed: %v\nraw=%s", err, raw)
			}
			var parsed struct {
				OK      bool `json:"ok"`
				Count   int  `json:"count"`
				Results []struct {
					OK      bool               `json:"ok"`
					Path    string             `json:"path"`
					Message string             `json:"message"`
					Errors  []contract.Problem `json:"errors"`
				} `json:"results"`
			}
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatal(err)
			}
			if parsed.OK || parsed.Count != 1 || len(parsed.Results) != 2 {
				t.Fatalf("parsed = %+v", parsed)
			}
			r0, r1 := parsed.Results[0], parsed.Results[1]
			if !r0.OK || r0.Path != "a.txt" || r0.Message != "Renaming to new.txt" || len(r0.Errors) != 0 {
				t.Fatalf("results[0] = %+v", r0)
			}
			if r1.OK || r1.Path != "b.csv" || len(r1.Errors) == 0 || r1.Errors[0].Code != contract.Runtime {
				t.Fatalf("results[1] = %+v", r1)
			}
		})
	}
}

func TestPartialBatchCopyPublishesSucceededItem(t *testing.T) {
	const script = `case "$1" in
check) echo 'No problems found in rules.yaml' ;;
run)
  for s in inbox/.ncly-organize-*; do stage="$s"; break; done
  /bin/cp inbox/a.txt "$stage/dest.txt"
  /bin/chmod 0644 "$stage/dest.txt"
  abs=$(cd "$stage" && pwd)/dest.txt
  printf '{"type":"START","simulate":false}\n'
  printf '{"type":"MSG","rule_nr":0,"level":"info","path":"a.txt","sender":"copy","msg":"Copy to %s"}\n' "$abs"
  printf '{"type":"MSG","rule_nr":1,"level":"error","path":"b.csv","sender":"move","msg":"[Errno 17] File exists"}\n'
  printf '{"type":"REPORT","success_count":1,"error_count":1}\n' ;;
*) exit 9 ;;
esac`
	c, registry, dir := setup(t, script)
	if err := os.WriteFile("inbox/b.csv", []byte("beta"), 0o600); err != nil {
		t.Fatal(err)
	}
	const rules = "rules:\n  - locations: [.]\n    filters: [{extension: txt}]\n    actions: [{copy: dest.txt}]\n  - locations: [.]\n    filters: [{extension: csv}]\n    actions: [{move: dest.txt/out.csv}]\n"
	if err := os.WriteFile("rules.yaml", []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"force": "true"}
	out := handle(t.Context(), c)
	ans := registry.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	if ans.Verdict != want {
		t.Fatalf("verdict = %+v, want %+v", ans.Verdict, want)
	}
	dest := filepath.Join(dir, "inbox", "dest.txt")
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("dest.txt stat = (%v, %v), want 0600", info, err)
	}
	assertUnchanged(t, "inbox/dest.txt", "alpha")
	assertNoStagingDir(t, "inbox")
	var jOut, jErr bytes.Buffer
	if err := ans.WriteJSON(&jOut, &jErr); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(jErr.String(), ".ncly-organize-") {
		t.Fatalf("staging dir leaked in JSON answer: %s", jErr.String())
	}
}
