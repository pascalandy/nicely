package contract

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestAuditMissingSchemas(t *testing.T) {
	m, err := ParseManifest([]byte(`format_version=1
contract_version=1
domain="demo"
[[commands]]
path="demo"
[[commands]]
path="demo group"
[[commands]]
path="demo group text"
result={kind="text"}
[[commands]]
path="demo read"
[[commands]]
path="demo plan"
modes={dry_run=true}
result.schema={type="object"}
`), "demo")
	if err != nil {
		t.Fatal(err)
	}
	m.Commands = append(m.Commands, Command{Path: []string{"demo", "write"}, Effects: &Effects{UserWrites: true}})
	issues := AuditManifest(m)
	var got []string
	for _, e := range issues {
		got = append(got, e.Data["Path"].(string)+" "+e.Rule)
	}
	want := []string{"demo read extension.schema_missing", "demo plan extension.dry_run_schema_missing", "demo write extension.schema_missing", "demo write extension.dry_run_schema_missing"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func auditResult(t *testing.T, normal, dry string) []RuleError {
	t.Helper()
	c := Command{Path: []string{"demo", "run"}, Modes: Modes{DryRun: dry != ""}}
	if err := json.Unmarshal([]byte(normal), &c.Result.Schema); err != nil {
		t.Fatal(err)
	}
	if dry != "" {
		if err := json.Unmarshal([]byte(dry), &c.Result.DryRunSchema); err != nil {
			t.Fatal(err)
		}
	}
	return AuditManifest(Manifest{Commands: []Command{c}})
}

func TestAuditProperties(t *testing.T) {
	const schema = `{"type":"object","required":["a","b","c","d","e","f","g","h","i"],
 "$defs":{"id":{"type":"string"}},
 "properties":{
 "a":{"$ref":"#/$defs/id"},
 "b":{"const":{"required":["literal"]}},
 "c":{"enum":[{"required":["literal"]}]},
 "d":{"oneOf":[{"type":"null"}]},
 "e":{"allOf":[{"type":"number"}]},
 "f":{"anyOf":[{"type":"integer"}]},
 "g":{"properties":{"x":{"type":"string"}}},
 "h":{"const":null},
 "i":{"type":"object","default":{"required":["literal"]}}}}`
	if got := auditResult(t, schema, ""); len(got) != 0 {
		t.Fatal(got)
	}
	const invalid = `{"required":["missing","empty","title"],
 "$defs":{"item":{"required":["id"]}},
 "properties":{"empty":{},"title":{"title":"Empty"},
 "items":{"items":{"$ref":"#/$defs/item"},"prefixItems":[{"required":["prefix"]}]},
 "nested":{"oneOf":[{"required":["one"]}],"allOf":[{"required":["all"]}],"anyOf":[{"required":["any"]}]}}}`
	issues := auditResult(t, invalid, "")
	var got []string
	for _, e := range issues {
		if e.Rule != "extension.schema_missing_property" {
			t.Fatal(e)
		}
		got = append(got, e.Data["Property"].(string))
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"all", "any", "empty", "id", "missing", "one", "prefix", "title"}) {
		t.Fatal(got)
	}
	if issues := auditResult(t, `{"$defs":{"x":{"$ref":"#/$defs/x"}},"$ref":"#/$defs/x"}`, ""); len(issues) == 0 {
		t.Fatal("accepted cycle")
	}
}

func TestAuditDryRun(t *testing.T) {
	const normal = `{"type":"object"}`
	for _, tc := range []struct{ dry, rule string }{
		{`{"required":["dry_run","pending_checks"],"properties":{"dry_run":{"const":true},"pending_checks":{"type":"array"}}}`, ""},
		{`{"$defs":{"checks":{"type":"array"}},"required":["pending_checks","dry_run"],"properties":{"dry_run":{"type":"boolean"},"pending_checks":{"$ref":"#/$defs/checks"}}}`, ""},
		{`{"required":["dry_run"],"properties":{"dry_run":{"type":"boolean"},"pending_checks":{"type":"array"}}}`, "extension.dry_run_schema_incomplete"},
		{`{"required":["pending_checks"],"properties":{"pending_checks":{"type":"array"}}}`, "extension.dry_run_schema_incomplete"},
		{`{"required":["dry_run","pending_checks"],"properties":{"dry_run":{"const":false},"pending_checks":{"type":"array"}}}`, "extension.dry_run_schema_incomplete"},
		{`{"required":["dry_run","pending_checks"],"properties":{"dry_run":{"type":"boolean"},"pending_checks":{"type":"object"}}}`, "extension.dry_run_schema_incomplete"},
		{`{"required":["dry_run","pending_checks"],"properties":{"dry_run":{"const":true},"pending_checks":{"type":"array","items":{"required":["id"]}}}}`, "extension.schema_missing_property"},
	} {
		got := auditResult(t, normal, tc.dry)
		if tc.rule == "" && len(got) != 0 || tc.rule != "" && (len(got) != 1 || got[0].Rule != tc.rule) {
			t.Errorf("%s: %v", tc.dry, got)
		}
	}
}

func TestAuditSameObject(t *testing.T) {
	for _, schema := range []string{
		`{"properties":{"plan":{"items":{
			"properties":{"output":{"type":"string"},"output_dir":{"type":"string"}},
			"oneOf":[{"required":["output"]},{"required":["output_dir"]}]}}}}`,
		`{"$defs":{"base":{"properties":{"id":{"type":"integer"}},"required":["name"]}},
			"$ref":"#/$defs/base","properties":{"name":{"type":"string"}},"required":["id"]}`,
		`{"allOf":[{"required":["id"]},{"allOf":[{"properties":{"id":{"type":"string"}}}]}],
			"anyOf":[{"required":["id"]}],"if":{"required":["id"]},"then":{"required":["id"]},
			"else":{"required":["id"]},"dependentSchemas":{"x":{"required":["id"]}}}`,
	} {
		if got := auditResult(t, schema, ""); len(got) != 0 {
			t.Errorf("%s: %v", schema, got)
		}
	}
}

func TestAuditPropertyScope(t *testing.T) {
	const schema = `{"properties":{"id":{"type":"string"},"child":{"required":["id"]}},
		"patternProperties":{"x":{"required":["id"]}},"additionalProperties":{"required":["id"]},
		"items":{"required":["id"]},"prefixItems":[{"required":["id"]}],"contains":{"required":["id"]},
		"unevaluatedItems":{"required":["id"]},"unevaluatedProperties":{"required":["id"]},
		"contentSchema":{"required":["id"]},"not":{"required":["ignored"]},"examples":[{"required":["ignored"]}],
		"oneOf":[{"properties":{"other":{"type":"integer"}}},{"required":["other"]}],
		"if":{"required":["x"]},"then":{"required":["x"]},"else":{"required":["x"]},
		"dependentSchemas":{"id":{"required":["x"]}}}`
	var got []string
	for _, issue := range auditResult(t, schema, "") {
		if issue.Rule != "extension.schema_missing_property" {
			t.Fatal(issue)
		}
		got = append(got, issue.Data["Name"].(string))
	}
	slices.Sort(got)
	want := []string{
		"schema.additionalProperties", "schema.contains", "schema.contentSchema", "schema.dependentSchemas.id",
		"schema.else", "schema.if", "schema.items", "schema.oneOf[1]", "schema.patternProperties.x",
		"schema.prefixItems[0]", "schema.properties.child", "schema.then", "schema.unevaluatedItems", "schema.unevaluatedProperties",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAuditInvalidSchema(t *testing.T) {
	for _, schema := range []string{
		`{"$schema":"https://json-schema.org/draft/2019-09/schema"}`,
		`{"$defs":{"flag":true},"$ref":"#/$defs/flag"}`,
	} {
		got := auditResult(t, schema, "")
		if len(got) != 1 || got[0].Rule != "extension.schema" || got[0].Data["Name"] != "schema" {
			t.Errorf("%s: %v", schema, got)
		}
	}
}
