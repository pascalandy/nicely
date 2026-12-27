package client

import "testing"

func TestFormats(t *testing.T) {
	for format, data := range map[string]string{"csv": "Group,Title,Username,Password,URL,Notes,TOTP,Icon,Modified,Created\n,A&B,,,,,,,,\n", "html": "<html><head></head><body><table><caption>A&amp;B</caption></table></body></html>"} {
		if !validTable(format, []byte(data), []string{"A&B"}) || validTable(format, []byte(data[:len(data)-1]), nil) || validTable(format, []byte(data), []string{"other"}) {
			t.Fatal(format)
		}
	}
	for _, job := range []string{"db-info", "merge-preview", "estimate", "generate", "diceware", "show-totp", "search", "show-attachments"} {
		if _, err := parse(job, "drift\n"); err == nil {
			t.Fatal(job)
		}
	}
	if r, err := parse("ls", "Test\nG/\nG/[empty]\n"); err != nil || r.Count != 2 {
		t.Fatal(r, err)
	}
}

func TestChange(t *testing.T) {
	raw := []byte("<KeePassFile><Root><Group><UUID>root</UUID><Entry><UUID>e</UUID><String><Key>Title</Key><Value>Test</Value></String></Entry></Group></Root></KeePassFile>")
	before, err := decodeTree(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	after, err := decodeTree(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	c := Client{job: "edit", args: []string{"db", "Test", "Fresh"}}
	if c.verifyChange(before, after) {
		t.Fatal("accepted no-op")
	}
	after.Nodes["e"] = node{Path: "Fresh"}
	after.Places["e"] = place{Title: "Fresh"}
	if !c.verifyChange(before, after) {
		t.Fatal("rejected rename")
	}
	after.Nodes["extra"] = node{Path: "Other"}
	if c.verifyChange(before, after) {
		t.Fatal("accepted unrelated change")
	}
}

func TestAttachmentRoundTrip(t *testing.T) {
	const raw = `<KeePassFile><Meta><Binaries><Binary ID="0">AP+ACg0=</Binary></Binaries></Meta><Root><Group><UUID>g</UUID><Entry><UUID>e</UUID><Binary><Key>file</Key><Value Ref="0"/></Binary></Entry></Group></Root></KeePassFile>`
	db, err := decodeTree([]byte(raw), true)
	if err != nil || string(db.Payload["e\x00file"]) != "\x00\xff\x80\n\r" {
		t.Fatal("binary data changed", err)
	}
	other, err := decodeTree([]byte(raw), true)
	if err != nil || !sameFiles(db, other) {
		t.Fatal(err)
	}
	other.Payload["e\x00file"] = nil
	if sameFiles(db, other) {
		t.Fatal("accepted data loss")
	}
}
