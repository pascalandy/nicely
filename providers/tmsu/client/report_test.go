package client

import "testing"

func TestReports(t *testing.T) {
	for _, tc := range []struct {
		action, raw string
		count       int
	}{
		{"files", "./one\ntwo\x00./three\x00", 2},
		{"files", "./truncated", -1},
		{"dupes", "Set of 2 duplicates:\n  ./a\n  ./b\n", 1},
		{"dupes", "Set of 3 duplicates:\n  ./a\n  ./b\n", -1},
		{"status", "M ./a\n! ./b\n", 2},
		{"status", "? ./a\n", -1},
		{"tags", "fruit\nyear=2015\n", 2},
		{"values", "", 0},
		{"info", "Database: db\nRoot path: .\nSize: nan\n", -1},
	} {
		got, ok := decode(tc.action, tc.raw)
		if ok != (tc.count >= 0) || ok && len(got.Items) != tc.count {
			t.Errorf("%s %q: %+v, valid %v", tc.action, tc.raw, got, ok)
		}
	}
}
