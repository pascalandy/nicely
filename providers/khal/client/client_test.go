package client

import (
	"bytes"
	"testing"
)

func TestDays(t *testing.T) {
	var r Result
	if !r.decode("list", []byte(`[]
[{"uid":"a","title":"Trip","start":"2026-12-24","end":"2026-12-26"}]`)) || r.Count != 1 || r.Events[0].Title != "Trip" {
		t.Fatal(r)
	}
	if !r.decode("list", []byte(`[{"uid":"a","title":"","start":"2026-12-24","end":"2026-12-26"}]`)) || r.Count != 1 || r.Events[0].Title != "" {
		t.Fatalf("explicit empty title should be preserved: %+v", r)
	}
	for _, bad := range []string{
		"null",
		"[{}]",
		"[null]",
		"[] [",
		"",
		`[{"uid":"a","start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"uid":"a","title":null,"start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"title":"Trip","start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"uid":null,"title":"Trip","start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"uid":"a","title":"Trip","end":"2026-12-26"}]`,
		`[{"uid":"a","title":"Trip","start":null,"end":"2026-12-26"}]`,
		`[{"uid":"a","title":"Trip","start":"2026-12-24"}]`,
		`[{"uid":"a","title":"Trip","start":"2026-12-24","end":null}]`,
	} {
		if r.decode("list", []byte(bad)) {
			t.Fatalf("expected decode to reject %s", bad)
		}
	}
}

func TestEvent(t *testing.T) {
	data := newEvent([]string{".", "test", "2026-12-25 10:00", "2026-12-25 11:00", "A,B;C"})
	if components(data)["test"] != 1 || !bytes.Contains(data, []byte(`SUMMARY:A\,B\;C`)) {
		t.Fatal(string(data))
	}
	for _, bad := range [][]byte{data[:len(data)-6], bytes.Repeat(data, 2), bytes.ReplaceAll(data, []byte("UID:test"), []byte("UID:"))} {
		if components(bad) != nil {
			t.Fatal(string(bad))
		}
	}
}
