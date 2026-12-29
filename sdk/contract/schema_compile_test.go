package contract

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateAnswer(t *testing.T) {
	c := Command{Result: Result{
		Kind:         ResultBatch,
		Schema:       map[string]any{"required": []any{"count"}, "properties": map[string]any{"count": map[string]any{"type": "integer", "minimum": 1, "maximum": 3}}},
		DryRunSchema: map[string]any{"required": []any{"dry_run"}, "properties": map[string]any{"dry_run": map[string]any{"const": true}}},
	}}
	for _, dry := range []bool{false, true} {
		v, err := Compile(AnswerSchema(c.Answer(dry)))
		if err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			line  string
			valid bool
		}{
			{`{"ok":true,"contract_version":1,"count":2,"results":[]}`, !dry},
			{`{"ok":true,"contract_version":1,"dry_run":true}`, dry},
			{`{"ok":true,"contract_version":1,"results":[]}`, false},
			{`{"ok":true,"contract_version":1,"count":"2","results":[]}`, false},
			{`{"ok":true,"contract_version":1,"count":4,"results":[]}`, false},
			{`{"ok":true,"contract_version":1,"count":1}`, false},
			{`{"ok":true,"contract_version":1,"dry_run":false}`, false},
			{`{"ok":false,"contract_version":1,"errors":[{"code":"RUNTIME","message":"failed","hint":"inspect"}]}`, true},
			{`{"ok":false,"contract_version":1}`, false},
			{`{bad}`, false},
		} {
			if err := v.Validate([]byte(test.line)); (err == nil) != test.valid {
				t.Errorf("dry=%v %s: %v", dry, test.line, err)
			}
		}
	}
}

func TestCompileLocalReferences(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "100%")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	schema := map[string]any{
		"$defs": map[string]any{"id": map[string]any{"const": 9007199254740993}},
		"type":  "array", "prefixItems": []any{map[string]any{"$ref": "#/$defs/id"}},
	}
	v, err := Compile(schema)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate([]byte("[9007199254740993]")); err != nil {
		t.Fatal(err)
	}
	if err := v.Validate([]byte("[9007199254740992]")); err == nil {
		t.Fatal("ignored prefixItems or rounded integer")
	}
	for _, ref := range []string{"https://example.com/a", "#/$defs/missing"} {
		if _, err := Compile(map[string]any{"$ref": ref}); err == nil {
			t.Errorf("accepted %s", ref)
		}
	}
}

func TestTextAnswer(t *testing.T) {
	c := Command{Result: Result{Kind: ResultText, Schema: map[string]any{}, DryRunSchema: map[string]any{}}}
	for _, dry := range []bool{false, true} {
		if kind, schema := c.Answer(dry); kind != ResultText || schema != nil {
			t.Errorf("dry=%v: got %q, %v", dry, kind, schema)
		}
	}
}
