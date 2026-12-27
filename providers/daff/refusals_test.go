package daff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestTableRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, text, id, ignore, flag, value string
	}{
		{"jagged", "id,v\n1,a,z\n", "", "", "", ""},
		{"latin", "id,v\n1,\xe9\n", "", "", "", ""},
		{"nul", "id,v\n1,\x00\n", "", "", "", ""},
		{"empty", "", "", "", "", ""},
		{"duplicate", "id,v\n1,a\n1,b\n", "id", "", "", ""},
		{"missing-id", sample, "absent", "", "", ""},
		{"missing-ignore", sample, "", "absent", "", ""},
		{"overlap", sample, "id", "id", "", ""},
		{"empty-id", sample, "", "", "", ""},
		{"empty-ignore", sample, "", "", "", ""},
		{"cell-budget", "id,v\n" + strings.Repeat("1,x\n", 100000), "", "", "", ""},
		{"ambiguous", "id,v;x\n1,a;b\n", "", "", "", ""},
		{"unknown", sample, "", "", "input-format", "yaml"},
		{"bad-context", sample, "", "", "context", "-1"},
		{"bad-columns", sample, "", "", "context-columns", "bad"},
		{"bad-tolerance", sample, "", "", "ignore-epsilon", "NaN"},
		{"wrong-kind", sample, "", "", "output-format", "html"},
		{"wrong-extension", sample, "", "", "output-format", "ssv"},
		{"html-copy", sample, "", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool(t, "exit 9")
			c := fixture(t, tc.text)
			dir := filepath.Dir(c.Args[0])
			c.Path = "daff diff"
			c.Args = []string{c.Args[0], c.Args[0], dir + "/d.csv"}
			c.Lists = map[string][]string{}
			if tc.id != "" || tc.name == "empty-id" {
				c.Lists["id"] = []string{tc.id}
			}
			if tc.ignore != "" || tc.name == "empty-ignore" {
				c.Lists["ignore"] = []string{tc.ignore}
			}
			if tc.flag != "" {
				c.Flags[tc.flag] = tc.value
			}
			code := contract.Code("DAFF_INPUT_INVALID")
			if tc.name == "cell-budget" {
				code = "DAFF_LIMIT"
			}
			if tc.name == "html-copy" {
				c.Path = "daff copy"
				c.Args = []string{c.Args[0], dir + "/out.html"}
			}
			if tc.flag == "output-format" || tc.name == "html-copy" {
				code = "DAFF_OUTPUT_INVALID"
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: code, Exit: 2}, dir)
		})
	}
}

func TestPatchRefusals(t *testing.T) {
	for _, tc := range []struct{ name, delta, output string }{
		{"sparse", "!,,,+++\n@@,id,v,note\n+,2,b,call back\n", "id,v,note\n1,a,NULL\n2,b,call back\n3,c,NULL\n"},
		{"last", "@@,id,v\n->,3,c->z\n", "id,v\n3,z\n1,a\n2,b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, "id,v\n1,a\n2,b\n3,c\n")
			dir := filepath.Dir(c.Args[0])
			delta := dir + "/changes.csv"
			if e := os.WriteFile(delta, []byte(tc.delta), 0o600); e != nil {
				t.Fatal(e)
			}
			c.Path = "daff patch"
			c.Args = []string{c.Args[0], delta, dir + "/result.csv"}
			tool(t, "printf '%s' '"+tc.output+"' > \"$3\"")
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DAFF_PATCH_MISMATCH", Exit: 2}, dir)
		})
	}
}
