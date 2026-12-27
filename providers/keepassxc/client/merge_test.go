package client

import (
	"strings"
	"testing"
)

func build(t *testing.T, body string) *tree {
	t.Helper()
	db, err := decodeTree([]byte("<KeePassFile><Root><Group><UUID>root</UUID>"+body+"</Group><DeletedObjects><DeletedObject><UUID>gone</UUID></DeletedObject></DeletedObjects></Root></KeePassFile>"), false)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func item(id, title, password string) string {
	return "<Entry><UUID>" + id + "</UUID><String><Key>Title</Key><Value>" + title + "</Value></String><String><Key>Password</Key><Value>" + password + "</Value></String></Entry>"
}

func work(body string) string {
	return "<Group><UUID>w</UUID><Name>Work</Name>" + body + "</Group>"
}

// One copy moves an entry, and the other one renames it. The merge has both changes.
func TestMerged(t *testing.T) {
	renamed := build(t, item("e", "New", "p")+item("gone", "Old", "p")+work(""))
	moved := build(t, work(item("e", "Alpha", "p")+item("b", "Beta", "q")))
	good := work(item("e", "New", "p") + item("b", "Beta", "q"))
	for name, tc := range map[string]struct {
		body string
		want bool
	}{
		"both changes":    {good, true},
		"kept entry":      {good + item("gone", "Old", "p"), true},
		"lost entry":      {work(item("e", "New", "p")), false},
		"another title":   {strings.Replace(good, "New", "Other", 1), false},
		"another content": {strings.Replace(good, ">p<", ">x<", 1), false},
		"another place":   {item("b", "Beta", "q") + work(item("e", "New", "p")), false},
		"unknown entry":   {good + item("z", "Z", "z"), false},
	} {
		if got := merged(renamed, moved, build(t, tc.body)); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSamePath(t *testing.T) {
	db := build(t, item("first", "Twin", "p")+item("second", "Twin", "q"))
	for range 50 {
		if id := db.find("Twin", false); id != "first" {
			t.Fatal(id)
		}
	}
}
