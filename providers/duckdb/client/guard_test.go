package client

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// TestSettings reads the forms that the parser gives for read_csv. A column with the same name is no setting.
func TestSettings(t *testing.T) {
	const file = `{"expression":{"class":"CONSTANT","literal":{"kind":"STRING","text":"./a.csv"}}}`
	call := func(name, rest string) string {
		return `{"from_table":{"type":"TABLE_FUNCTION","function":{"function_name":"` + name + `","arguments":[` + file + rest + `]}}}`
	}
	compare := `,{"expression":{"type":"COMPARE_EQUAL","left":{"column_names":["Skip"]},"right":{"literal":{"text":"0"}}}}`
	for tree, want := range map[string]settings{
		call("read_csv", compare): {"a.csv": {"skip"}},
		call("read_csv_auto", `,{"name":"quote","expression":{"literal":{"text":"x"}}}`): {"a.csv": {"quote"}},
		call("read_json", compare): {},
		`{"where_clause":{"type":"COMPARE_EQUAL","left":{"column_names":["comment"]}}}`: {},
	} {
		var parsed any
		if err := json.Unmarshal([]byte(tree), &parsed); err != nil {
			t.Fatal(err)
		}
		got := settings{}
		if got.collect(parsed); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v", tree, got)
		}
	}
}

func TestWithout(t *testing.T) {
	guess := dialect{Delimiter: ",", Quote: none, Comment: "#", SkipRows: 2}
	for name, want := range map[string]dialect{
		"skip": {",", none, "#", 0}, "comment": {",", none, none, 2}, "quote": {",", "", "#", 2}, "header": guess,
	} {
		if got := guess.without([]string{name}); got != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestHiddenSQL(t *testing.T) {
	for _, name := range []string{"query", "QUERY", "json_execute_serialized_sql"} {
		if reads(map[string]any{"from": []any{map[string]any{"function_name": name}}}) {
			t.Errorf("%s passes", name)
		}
	}
	if !reads(map[string]any{"function_name": "query_table", "type": "TABLE_FUNCTION"}) || slices.Contains(readNodes, "COPY_QUERY_NODE") {
		t.Error("a read is refused")
	}
}
