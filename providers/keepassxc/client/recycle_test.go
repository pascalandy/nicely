package client

import (
	"slices"
	"testing"
)

func folder(id, name, body string) string {
	return "<Group><UUID>" + id + "</UUID><Name>" + name + "</Name>" + body + "</Group>"
}

func TestRecycleByID(t *testing.T) {
	a, b := item("a", "Alpha", "p"), item("b", "Beta", "q")
	bin := func(body string) string { return folder("bin", "Recycle Bin", body) }
	plain := func(body string) string { return folder("plain", "Recycle Bin", body) }
	first, second := folder("s1", "Sub", a), folder("s2", "Sub", b)
	for _, tc := range []struct{ job, path, old, new string }{
		{"rmdir", "Recycle Bin/Sub", bin(first + second), bin(second)},
		{"rmdir", "Work", work(a) + folder("w2", "Work", b), bin(work(a)) + folder("w2", "Work", b)},
		{"rm", "Recycle Bin/Beta", bin(a) + plain(b), bin(a+b) + plain("")},
		{"rmdir", "Recycle Bin", plain(b) + bin(a), bin(a + plain(b))},
	} {
		t.Run(tc.job+tc.path, func(t *testing.T) {
			before, after := build(t, tc.old), build(t, tc.new)
			before.Bin, after.Bin = "bin", "bin"
			c := Client{job: tc.job, args: []string{"db", tc.path}}
			if !c.verifyChange(before, after) {
				t.Error("rejected correct subtree")
			}
			if c.verifyChange(before, before) {
				t.Error("accepted no-op")
			}
			after.Places["b"] = place{"wrong", "Beta"}
			if c.verifyChange(before, after) {
				t.Error("accepted unrelated parent change")
			}
		})
	}
}

func TestActiveTitles(t *testing.T) {
	db := build(t, folder("bin", "Recycle Bin", folder("s", "Sub", item("a", "Alpha", "p")))+folder("plain", "Recycle Bin", item("b", "Beta", "q")))
	db.Bin = "bin"
	if !slices.Equal(db.titles(true), []string{"Beta"}) || !slices.Equal(db.titles(false), []string{"Alpha", "Beta"}) {
		t.Fatal(db.titles(true))
	}
}

func TestSameNamedDestination(t *testing.T) {
	db := build(t, work(item("a", "Alpha", "p"))+folder("other", "Work", item("b", "Beta", "q")))
	c := Client{job: "edit", args: []string{"db", "Work/Alpha", "Beta"}}
	if err := c.checkTarget(db); err != nil {
		t.Fatal(err)
	}
}
