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
	for _, bad := range []string{"null", "[{}]", "[] [", ""} {
		if r.decode("list", []byte(bad)) {
			t.Fatal(bad)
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
