package client

import (
	"slices"
	"testing"
)

func TestComplete(t *testing.T) {
	for _, tc := range []struct{ word, suggestion, want string }{
		{"wrld.", "world", "world."},
		{"wrld...", "world", "world..."},
		{"wrld", "world", "world"},
		{"a.b", "a.c", "a.c"},
		{"xtc.", "etc.", "etc."},
		{"xtc...", "etc.", "etc..."},
		{"xtc", "etc.", "etc."},
		{"...wrld.", "world", "...world."},
		{".wrld", ".world", ".world"},
		{"...", "x", "x"},
	} {
		if got := complete(tc.word, tc.suggestion); got != tc.want {
			t.Errorf("%s: %s", tc.word, got)
		}
	}
	if got := completeAll("Bspp.", []string{"Bsp", "Bsp.", "Bspw"}); !slices.Equal(got, []string{"Bsp.", "Bspw."}) {
		t.Error(got)
	}
	for line, want := range map[string]string{
		`2s/wrld\.\./world/g; # a wrld.. b/c`: `2s/wrld\.\./world../g; # a wrld.. b/c`, `1s/xtc\./etc./g; # xtc.`: `1s/xtc\./etc./g; # xtc.`, `1s/a\.b/ab/g; # a.b`: `1s/a\.b/ab/g; # a.b`,
		`1s/w\/rld\./w\/orld/g; # w/rld.`: `1s/w\/rld\./w\/orld./g; # w/rld.`, `1s/\.\.wrld/world/g; # ..wrld`: "", "other": "other",
	} {
		if got, ok := completeSed(line); got != want || ok != (want != "") {
			t.Errorf("%s: %s", line, got)
		}
	}
}

func TestReplay(t *testing.T) {
	steps := []Replacement{{1, "wrld.", "world"}, {1, "wrld.", "world"}, {2, "xtc...", "etc."}, {3, "...hello", "hell"}}
	if got, ok := replay("a wrld. (wrld.)\nxtc...\n...hello", "a world (world)\netc.\nhell", steps); !ok || got != "a world. (world.)\netc...\n...hello" {
		t.Errorf("%q %v", got, ok)
	}
	if got, ok := replay("a wrld. b.", "a world b", steps[:1]); ok {
		t.Errorf("a lost period passed: %q", got)
	}
}
