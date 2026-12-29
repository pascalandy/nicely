package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeReviewFixture(t *testing.T, dir, defect string) {
	t.Helper()
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if defect != "missing intake" {
		write("intake.toml", "[[facts]]\nkind='unknown'\nstatement='Version support.'")
	}
	write("skill/SKILL.md", "Use `ncly qpdf check`.")
	manifest := `format_version=1
contract_version=1
domain="qpdf"
[[commands]]
path="qpdf"
summary="qpdf.summary"
`
	for _, name := range []string{"check", "last"} {
		manifest += `[[commands]]
path="qpdf ` + name + `"
summary="qpdf.` + name + `"
effects={user_writes=false, network=false, paid=false}
[commands.result.schema]
type="object"
required=["count"]
properties={count={type="integer"}}
`
	}
	plan := `{"Cases":[{"ID":"both","Assertions":[
		{"Job":"check","ID":"check","Args":["check","--json"],"Expected":{"Fields":{"count":1}}},
		{"Job":"last","ID":"last","Args":["last","--json"],"Expected":{"Fields":{"count":1}}}
	]}]}`
	switch defect {
	case "schema debt":
		manifest = strings.Replace(manifest, `required=["count"]`, `required=["other"]`, 1)
	case "plan drift":
		plan = strings.Replace(plan, "count", "typo", 1)
	case "safety debt":
		// This exact command has an offline baseline entry. The live check must still refuse it.
		manifest += `[[commands]]
path="qpdf decrypt"
summary="qpdf.decrypt"
effects={user_writes=true, network=false, paid=false}
modes={dry_run=true}
[commands.result.schema]
type="object"
required=["count"]
properties={count={type="integer"}}
[commands.result.dry_run_schema]
type="object"
required=["dry_run","pending_checks"]
properties={dry_run={const=true},pending_checks={type="array"}}
`
	}
	write("manifest.toml", manifest)
	write("live.json", plan)
}
