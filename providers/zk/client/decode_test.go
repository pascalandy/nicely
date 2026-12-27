package client

import "testing"

func TestDecode(t *testing.T) {
	for _, tc := range []struct{ command, valid, invalid string }{
		{"list", `[{"path":"a.md"}]`, `[{}]`},
		{"tags", `[{"name":"a","noteCount":2}]`, `[{"name":"a"}]`},
		{"graph", `{"notes":[],"links":[]}`, `{"notes":[]}`},
		{"config", `{}`, `null`},
		{"index", "Indexed 1 note in 0s\n  + 1 added\n  ~ 0 modified\n  - 0 removed\n", "Indexed one note"},
	} {
		r := Request{Command: tc.command}
		if r.decode([]byte(tc.valid)) == nil || r.decode([]byte(tc.invalid)) != nil {
			t.Errorf("unexpected decoding for %s", tc.command)
		}
	}
}

func TestEmptyResults(t *testing.T) {
	for cmd, key := range map[string]string{"list": "notes", "tags": "tags"} {
		r := Request{Command: cmd}
		for _, data := range []string{"", " \n"} {
			got := r.decode([]byte(data))
			if rows, ok := got[key].([]fields); !ok || rows == nil || len(rows) != 0 || got["count"] != 0 {
				t.Fatalf("%s: %v", cmd, got)
			}
		}
		for _, bad := range []string{"[", "null", "[{}"} {
			if r.decode([]byte(bad)) != nil {
				t.Errorf("accepted %q", bad)
			}
		}
	}
}
