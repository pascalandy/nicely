package client

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestASCIIIdentifiers(t *testing.T) {
	names := []string{"Été", "été", "MixedCase"}
	for want, actual := range map[string]string{"ÉTé": "Été", "éTé": "été", "Eté": "", "mixedCASE": "MixedCase", "ÉTÉ": ""} {
		if got := canonical(names, want); got != actual {
			t.Fatal(want, got)
		}
	}
}

func TestTableHeaderEscaping(t *testing.T) {
	names := []string{"a\tb", "a\nb"}
	out, err := render(names, []map[string]json.RawMessage{{names[0]: json.RawMessage("42"), names[1]: json.RawMessage("99")}}, "table")
	if err != nil || names[0] != "a\tb" || names[1] != "a\nb" || !strings.Contains(out, "42") || !strings.Contains(out, "99") || !strings.Contains(out, `a\tb`) || !strings.Contains(out, `a\nb`) {
		t.Fatal(out, err)
	}
}
