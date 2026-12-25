package client

import (
	"strings"
	"testing"
)

// TestExpressionKeepsTextsInLiterals checks that a text of the caller never leaves its Perl string.
func TestExpressionKeepsTextsInLiterals(t *testing.T) {
	for _, regex := range []bool{false, true} {
		code, err := Rule{Find: `a'.system(1).'\`, HasFind: true, Replace: `b\'; die; '`, HasReplace: true, Regex: regex}.expression()
		if err != nil {
			t.Fatal(err)
		}
		for _, literal := range []string{`'a\'.system(1).\'\\'`, `'b\\\'; die; \''`} {
			if !strings.Contains(code, literal) {
				t.Errorf("regex %v: %s lacks %s", regex, code, literal)
			}
		}
	}
}

func TestTemplate(t *testing.T) {
	texts, groups, err := Rule{Regex: true, Replace: "$2-$$$19"}.template()
	if err != nil || strings.Join(texts, "|") != "|-$|9" || len(groups) != 2 || groups[0] != 2 || groups[1] != 1 {
		t.Fatalf("%q %v %v", texts, groups, err)
	}
	for _, bad := range []string{"$", "$0", "${1}", "$&"} {
		if _, _, err := (Rule{Regex: true, Replace: bad}).template(); err == nil {
			t.Errorf("%q passes", bad)
		}
	}
}
