package client

import "testing"

func TestFormats(t *testing.T) {
	for _, tc := range []struct{ kind, good, bad string }{
		{"csv", "id,v\n1,001\n", "id,v\n1,\"cut"},
		{"tsv", "id\tv\n1\t\n", "id\tv\n1\n"},
		{"json", `[{"v":null,"n":9223372036854775807,"f":1.234567890123456789}]`, `[{"n":1}`},
		{"nl", "{\"id\":1}\n{\"id\":2}", "{\"id\":1}\n{"},
	} {
		if !validRows([]byte(tc.good), tc.kind) || validRows([]byte(tc.bad), tc.kind) || validRows([]byte{255}, tc.kind) {
			t.Error(tc.kind)
		}
	}
}

func TestNamesAndObjects(t *testing.T) {
	for _, data := range []string{`{"prénom":"Jo","code postal":"001"}`, `[{"a":[1,{"b":true}]}]`} {
		if !validRows([]byte(data), "json") {
			t.Fatal(data)
		}
	}
	for _, data := range []string{"a\tb\n", "a\tA\n1\t2\n"} {
		if validRows([]byte(data), "tsv") {
			t.Fatal(data)
		}
	}
	for _, sql := range []string{"WITH c AS (VALUES(1)) DELETE FROM items", "SELECT 1; ATTACH 'x' AS y", "SELECT 'unterminated", "SELECT 1 /*"} {
		if validSQL(sql, false) {
			t.Error(sql)
		}
	}
}

func validRows(data []byte, kind string) bool { return recordCount(data, kind, nil) > 0 }

func TestRecordCount(t *testing.T) {
	for _, tc := range []struct {
		data, kind string
		n          int
	}{
		{"id,v\n1,\"a\nb\"\n2,c\n", "csv", 2},
		{"id\tv\n1\ta\n2\tb\n", "tsv", 2},
		{`{"id":1}`, "json", 1},
		{`[{"id":1},{"id":2}]`, "json", 2},
		{"{\"id\":1}\n{\"id\":2}\n", "nl", 2},
	} {
		if got := recordCount([]byte(tc.data), tc.kind, nil); got != tc.n {
			t.Error(tc, got)
		}
	}
}
