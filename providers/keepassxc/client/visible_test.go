package client

import (
	"strings"
	"testing"
)

func TestVisibleMerge(t *testing.T) {
	makeTree := func(extra string) *tree {
		return build(t, strings.Replace(item("e", "Site", "pw"), "</Entry>", extra+"</Entry>", 1))
	}
	base := makeTree("")
	for _, extra := range []string{"<Tags>new</Tags>", "<Times><ExpiryTime>tomorrow</ExpiryTime></Times>", "<IconID>17</IconID>", "<String><Key>UserName</Key><Value>new</Value></String>", "<String><Key>Custom</Key><Value>new</Value></String>"} {
		edited := makeTree(extra)
		if sameVisible(base, edited) || merged(base, base, edited) || !merged(base, edited, edited) {
			t.Errorf("wrong merge verdict for %s", extra)
		}
	}
	history := makeTree("<History>" + item("e", "Old", "pw") + "</History>")
	if !sameVisible(base, history) || !merged(base, base, history) {
		t.Fatal("history alone changed content")
	}
}

func TestSlashTitles(t *testing.T) {
	before := build(t, item("a", "AC/DC", "p")+work(item("b", "Mail/IMAP", "q"))+folder("d", "Dest", ""))
	edit := Client{job: "edit", args: []string{"db", "AC/DC", "Band"}}
	after := build(t, item("a", "Band", "p")+work(item("b", "Mail/IMAP", "q"))+folder("d", "Dest", ""))
	if !edit.verifyChange(before, after) {
		t.Error("root rename")
	}
	move := Client{job: "mv", args: []string{"db", "Work/Mail/IMAP", "Dest"}}
	after = build(t, item("a", "AC/DC", "p")+work("")+folder("d", "Dest", item("b", "Mail/IMAP", "q")))
	if !move.verifyChange(before, after) {
		t.Error("nested move")
	}
}

func TestEntryLookup(t *testing.T) {
	db := build(t, item("root", "Work/Alpha", "p")+work(item("nested", "Alpha", "q")+folder("s", "Sub", item("first", "Dup", "p")))+folder("d", "Dest", item("second", "Dup", "q")))
	for arg, want := range map[string]string{"Alpha": "nested", "/Alpha": "", "Work/Alpha": "root", "/Work/Alpha": "root", "Dup": "first", "Dest/Dup": "second", "/Work/Sub/Dup": "first", "//Work/Alpha": "", "Alpha/": "", "alpha": ""} {
		if got := db.find(arg, false); got != want {
			t.Errorf("%q: %q want %q", arg, got, want)
		}
	}
}

func TestCodes(t *testing.T) {
	for _, s := range []string{"4N73W", "2N73WQ", "12345", "0123456789", "12345678"} {
		if _, err := parse("show-totp", s+"\n"); err != nil {
			t.Error(s)
		}
	}
	for _, s := range []string{"ERROR", "invalid code", "12345 6", "ABCDE", "12345678901", ""} {
		if _, err := parse("show-totp", s+"\n"); err == nil {
			t.Error(s)
		}
	}
}

func TestAttachmentNotes(t *testing.T) {
	r, err := parse("show-attachments", "Notes: a\nAttachments:\nnot a file\nUuid: {}\nTags: \n\nAttachments:\n  f (5 B)\n")
	if err != nil || r.Count != 1 || r.Value != "f (5 B)" {
		t.Fatal("notes leaked into attachment list")
	}
}

func TestMergeAttachmentBytes(t *testing.T) {
	makeDB := func(payload string) *tree {
		raw := `<KeePassFile><Meta><Binaries><Binary ID="0">` + payload + `</Binary></Binaries></Meta><Root><Group><UUID>g</UUID><Entry><UUID>e</UUID><Binary><Key>file</Key><Value Ref="0"/></Binary></Entry></Group></Root></KeePassFile>`
		db, err := decodeTree([]byte(raw), false)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	a, b := makeDB("YQ=="), makeDB("Yg==")
	if sameVisible(a, b) || merged(a, a, b) || !merged(a, b, b) {
		t.Fatal("ignored replacement attachment")
	}
}

func TestMergeTimeFormat(t *testing.T) {
	if timestamp("CfPC4g4AAAA=") != "2026-12-27T11:52:41Z" {
		t.Fatal("KDBX upgrade changed timestamp")
	}
}
