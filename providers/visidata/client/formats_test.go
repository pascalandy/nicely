package client

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestWholeFile(t *testing.T) {
	for format, want := range map[string]string{
		"csv":    "a,b\r\nx,2\r\n",
		"json":   "[{\"a\":\"x\",\"b\":\"2\"}]\n",
		"jsonl":  "{\"a\":\"x\",\"b\":\"2\"}\n",
		"jsonla": "[\"a\",\"b\"]\n[\"x\",\"2\"]\n",
		"fixed":  "a b \nx 2 \n",
		"md":     "|a                   |b                   |\n|--------------------|--------------------|\n|x                   |2                   |\n\n",
		"jira":   "||a                   ||b                   ||\n|x                   |2                   |\n\n",
		"html":   "<h2>input</h2><table id=\"input\">\n<tr><th>a</th><th>b</th></tr>\n<tr><td>x</td><td>2</td></tr>\n</table>",
		"usv":    "a␟b␞x␟2␞", "psv": "a|b\nx|2\n",
		"lsv": "a: x\nb: 2\n\n", "rec": "\ufeff%rec: input\na: x\nb: 2\n\n\n",
	} {
		t.Run(format, func(t *testing.T) {
			r := Request{Format: format, Rows: [][]string{{"a", "b"}, {"x", "2"}}}
			check := func(data string) bool { return r.verify(t.Context(), provider.Call{}, nil, "", []byte(data)) }
			if !check(want) || check(want+"junk") || check(want[:len(want)/2]) {
				t.Fatal("wrong content check")
			}
			r.Rows[1][1] = "3"
			if check(want) {
				t.Fatal("changed cell accepted")
			}
		})
	}
}

func TestByteLimit(t *testing.T) {
	file := t.TempDir() + "/input"
	if err := os.WriteFile(file, make([]byte, 900000), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := read(file, 900000); err != nil || len(data) != 900000 {
		t.Fatal(err)
	}
}

func TestLossyCells(t *testing.T) {
	for format, v := range map[string]string{"psv": "x|y", "md": "x|y", "usv": "x␞y", "lsv": " x", "rec": "x ", "fixed": "x "} {
		t.Run(format, func(t *testing.T) {
			r := Request{Format: format, Rows: [][]string{{"a"}, {v}}}
			if r.canSave() {
				t.Fatal("accepted ambiguous value")
			}
		})
	}
}
