package client

import (
	"slices"
	"testing"
)

func TestPeriods(t *testing.T) {
	for _, tc := range []struct{ from, to, kept, word, bare string }{
		{"wrld.", "world", "world.", "wrld", "world"},
		{"wrld...", "world", "world...", "wrld", "world"},
		{"xtc.", "etc.", "etc.", "xtc", "etc"},
		{"wrld", "world", "world", "wrld", "world"},
		{"wrld", "etc.", "etc.", "wrld", "etc."},
		{"a.b", "a.c", "a.c", "a.b", "a.c"},
		{"...", "x", "x...", "...", "x"},
	} {
		if got := keepPeriods(tc.from, tc.to); got != tc.kept {
			t.Errorf("%s: %s", tc.from, got)
		}
		if word, bare := barePair(tc.from, []string{tc.to}); word != tc.word || !slices.Equal(bare, []string{tc.bare}) {
			t.Errorf("%s: %s %v", tc.from, word, bare)
		}
	}
	for line, want := range map[string]string{
		`2s/wrld\.\./world/g; # a wrld.. b/c`: `2s/wrld\.\./world../g; # a wrld.. b/c`, `1s/xtc\./etc./g; # xtc.`: `1s/xtc\./etc./g; # xtc.`, `1s/a\.b/ab/g; # a.b`: `1s/a\.b/ab/g; # a.b`, `1s/wrld/world/g; # wrld.`: `1s/wrld/world/g; # wrld.`,
	} {
		if got := keepSedPeriods(line); got != want {
			t.Errorf("%s: %s", line, got)
		}
	}
}

func TestReplayKeepsPeriods(t *testing.T) {
	steps := []Replacement{{1, "wrld.", "world"}, {1, "wrld.", "world"}, {2, "xtc.", "etc."}}
	if got, ok := replay("a wrld. (wrld.)\nxtc.", "a world (world)\netc.", steps); !ok || got != "a world. (world.)\netc." {
		t.Errorf("%q %v", got, ok)
	}
	if got, ok := replay("a wrld. b.", "a world b", steps[:1]); ok {
		t.Errorf("a lost period passed: %q", got)
	}
}
