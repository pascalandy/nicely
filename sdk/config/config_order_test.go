package config

import (
	"reflect"
	"testing"
)

// TestLoadValuesIgnoresMapOrder reads one file whose quoted key "skill.paths"
// holds a dot, beside the table key paths of [skill]. Doctor names the quoted
// key unknown, so the table sets skill.paths. Configuration in contract.md
// says that each resolved value keeps its source, so every read must agree.
// At a11788bc, Values.add walks a Go map, and either key wins.
func TestLoadValuesIgnoresMapOrder(t *testing.T) {
	p := files(t, "\"skill.paths\" = [\"/a\"]\n[skill]\npaths = [\"/b\"]\n", "")
	want := Value{Key: "skill.paths", Value: []any{"/b"}, Source: p.Shared}
	for range 50 {
		got, err := LoadValues(p)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got["skill.paths"], want) {
			t.Fatalf("skill.paths = %v, want %v", got["skill.paths"], want)
		}
	}
}
