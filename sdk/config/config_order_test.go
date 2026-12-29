package config

import (
	"reflect"
	"testing"
)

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

func TestQuotedKeyDoesNotSetAPath(t *testing.T) {
	got, err := LoadValues(files(t, "\"skill.paths\" = [\"/a\"]\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := got["skill.paths"]; ok {
		t.Fatalf("quoted key set %v", v)
	}
}
