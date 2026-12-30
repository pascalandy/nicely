package csvkit

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestNoDelimiterGuessing(t *testing.T) {
	c, _ := fixture(t, "json")
	if err := os.WriteFile(c.Args[0], []byte("full name\nsmith john\ndoe jane\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "csvjson", `case " $* " in
 *" --snifflimit 0 "*) printf '[{"full name":"smith john"},{"full name":"doe jane"}]' ;;
 *) exit 1 ;;
 esac`)
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 || !strings.Contains(out.Data.(fields)["output"].(string), "full name") {
		t.Fatal(out)
	}
}

func TestTSVInput(t *testing.T) {
	c, _ := fixture(t, "convert")
	c.Args[0] += ".TSV"
	if err := os.WriteFile(c.Args[0], []byte("name\tid\nSmith, John\t007\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "in2csv", `case " $* " in
 *" --snifflimit 0 --tabs --format csv "*) printf 'name,id\n"Smith, John",007\n' ;;
 *) exit 1 ;;
 esac`)
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 || out.Data.(fields)["output"] != "name,id\n\"Smith, John\",007\n" {
		t.Fatal(out)
	}
}

func TestInputVerdicts(t *testing.T) {
	for _, tc := range []struct {
		job, bin, content, arg string
		code                   contract.Code
	}{
		{"cut", "csvcut", "id,name\n3,\"Bo", "id", client.CodeRows},
		{"cut", "csvcut", "", "id", client.CodeEmpty},
		{"cut", "csvcut", "a,b\n\xff\xfe,1\n", "a", client.CodeEncoding},
		{"export", "sql2csv", "SQLite format 3\x00", "SELECT 1", client.CodeDatabase},
	} {
		t.Run(string(tc.code), func(t *testing.T) {
			c, _ := fixture(t, tc.job)
			if err := os.WriteFile(c.Args[0], []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			c.Args = append(c.Args, tc.arg)
			fake(t, tc.bin, "exit 1")
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: 2}, c.Args[0])
		})
	}
}

func TestInlineDryRun(t *testing.T) {
	c, _ := fixture(t, "cut")
	c.Args = append(c.Args, "city")
	fake(t, "csvcut", "printf 'city\\nRome\\n'")
	var b bytes.Buffer
	c.JSON = false
	c.Stdout = &b
	c.Flags = map[string]string{"dry-run": "true"}
	got := handle(t.Context(), c)
	if len(got.Errors) > 0 || b.String() != "Would return the result on standard output.\n" {
		t.Fatal(got, b.String())
	}
}
