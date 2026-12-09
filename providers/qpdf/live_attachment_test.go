package qpdf

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLiveAttachments proves each job that lists, extracts, adds, removes,
// or copies attachments.
func TestLiveAttachments(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	pw, opw := out("pw.txt"), out("opw.txt")
	for path, text := range map[string]string{pw: "secret\n", opw: "owner\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	note := f["note.txt"]
	ok(t, dir, "attachment", "add", f["plain.pdf"], note, "--id", "note", "--description", "A note", "--mimetype", "text/plain", "-o", out("att.pdf"))
	ok(t, dir, "encryption", "add", out("att.pdf"), "-o", out("att-locked.pdf"), "--bits", "256", "--user-password-file", pw, "--owner-password-file", opw)
	add := func(name string, args ...string) []string {
		return append([]string{"attachment", "add", f["plain.pdf"], note, "-o", out(name)}, args...)
	}
	first := func(t *testing.T, name string) result {
		return ok(t, dir, "attachment", "list", out(name), "--details")
	}
	runReads(t, dir, []readCase{
		{id: "list-attachments", args: []string{"attachment", "list", out("att.pdf")}, check: func(t *testing.T, r result) {
			equal(t, r, "note", "attachments", 0, "key")
			equal(t, r, nil, "attachments", 0, "description")
		}},
		{id: "list-attachments-details", args: []string{"attachment", "list", out("att.pdf"), "--details"}, check: func(t *testing.T, r result) {
			equal(t, r, "A note", "attachments", 0, "description")
			equal(t, r, "text/plain", "attachments", 0, "mime_type")
		}},
	})
	runWrites(t, dir, []writeCase{
		{id: "show-attachment", args: []string{"attachment", "extract", out("att.pdf"), "note", "-o", out("note-out.txt")}, flags: []string{"--show-attachment"}, check: func(t *testing.T, r result) {
			if read(t, out("note-out.txt")) != read(t, note) {
				t.Fatal("the extracted bytes differ from the attached file")
			}
		}},
		{id: "add-attachment", args: add("a1.pdf"), flags: []string{"--add-attachment"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a1.pdf"), "note.txt", "attachments", 0, "key")
		}},
		{id: "add-attachment-key", args: add("a2.pdf", "--id", "memo"), flags: []string{"--add-attachment", "--key"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a2.pdf"), "memo", "attachments", 0, "key")
		}},
		{id: "add-attachment-filename", args: add("a3.pdf", "--filename", "shown.txt"), flags: []string{"--add-attachment", "--filename"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a3.pdf"), "shown.txt", "attachments", 0, "filename")
		}},
		{id: "add-attachment-description", args: add("a4.pdf", "--description", "Minutes"), flags: []string{"--add-attachment", "--description"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a4.pdf"), "Minutes", "attachments", 0, "description")
		}},
		{id: "add-attachment-mimetype", args: add("a5.pdf", "--mimetype", "text/markdown"), flags: []string{"--add-attachment", "--mimetype"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a5.pdf"), "text/markdown", "attachments", 0, "mime_type")
		}},
		{id: "add-attachment-creationdate", args: add("a6.pdf", "--created", "D:20210207161528-05'00'"), flags: []string{"--add-attachment", "--creationdate"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a6.pdf"), "D:20210207161528-05'00'", "attachments", 0, "created")
		}},
		{id: "add-attachment-moddate", args: add("a7.pdf", "--modified", "D:20210207211528Z"), flags: []string{"--add-attachment", "--moddate"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a7.pdf"), "D:20210207211528Z", "attachments", 0, "modified")
		}},
		{id: "add-attachment-replace", args: []string{"attachment", "add", out("att.pdf"), note, "--id", "note", "--description", "New", "--replace", "-o", out("a8.pdf")}, flags: []string{"--add-attachment", "--key", "--replace"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "a8.pdf"), "New", "attachments", 0, "description")
		}},
		{id: "remove-attachment", args: []string{"attachment", "remove", out("att.pdf"), "note", "-o", out("detached.pdf")}, flags: []string{"--remove-attachment"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "detached.pdf"), nil, "attachments", 0)
		}},
		{id: "copy-attachments", args: []string{"attachment", "copy", f["other.pdf"], "--from", out("att.pdf"), "-o", out("c1.pdf")}, flags: []string{"--copy-attachments-from"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "c1.pdf"), "note", "attachments", 0, "key")
		}},
		{id: "copy-attachments-prefix", args: []string{"attachment", "copy", f["other.pdf"], "--from", out("att.pdf"), "--prefix", "src-", "-o", out("c2.pdf")}, flags: []string{"--copy-attachments-from", "--prefix"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "c2.pdf"), "src-note", "attachments", 0, "key")
		}},
		{id: "copy-attachments-password", args: []string{"attachment", "copy", f["other.pdf"], "--from", out("att-locked.pdf"), "--from-password-file", pw, "-o", out("c3.pdf")}, flags: []string{"--copy-attachments-from", "--password"}, check: func(t *testing.T, r result) {
			equal(t, first(t, "c3.pdf"), "note", "attachments", 0, "key")
		}},
	})
}

// TestLiveJSON proves each job that exports, imports, or updates qpdf JSON.
func TestLiveJSON(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	if err := os.Mkdir(out("streams"), 0o755); err != nil {
		t.Fatal(err)
	}
	patch := `{"qpdf":[{"jsonversion":2},{"obj:1 0 R":{"value":{"/Type":"/Catalog","/Pages":"2 0 R","/Lang":"u:fr"}}}]}`
	if err := os.WriteFile(out("patch.json"), []byte(patch), 0o600); err != nil {
		t.Fatal(err)
	}
	export := func(name string, args ...string) []string {
		return append([]string{"json", "export", f["plain.pdf"], "-o", out(name)}, args...)
	}
	runWrites(t, dir, []writeCase{
		{id: "json", args: export("all.json"), flags: []string{"--json"}, check: func(t *testing.T, r result) {
			v := decodeFile(t, out("all.json"))
			if at(v, "version") != float64(2) || at(v, "pages", 2, "pageposfrom1") != float64(3) {
				t.Fatalf("got version %v and pages %v, want 2 and 3 pages", v["version"], v["pages"])
			}
		}},
		{id: "json-key", args: export("pages.json", "--only", "pages"), flags: []string{"--json", "--json-key"}, check: func(t *testing.T, r result) {
			if v := decodeFile(t, out("pages.json")); len(v) != 3 || v["pages"] == nil {
				t.Fatalf("got the keys of %v, want version, parameters, and pages", v)
			}
		}},
		{id: "json-object", args: export("trailer.json", "--only", "qpdf", "--object", "trailer"), flags: []string{"--json", "--json-object"}, check: func(t *testing.T, r result) {
			if objects, _ := at(decodeFile(t, out("trailer.json")), "qpdf", 1).(map[string]any); len(objects) != 1 || objects["trailer"] == nil {
				t.Fatalf("got the objects %v, want the trailer alone", objects)
			}
		}},
		{id: "json-stream-data", args: export("inline.json", "--only", "qpdf", "--object", "11", "--streams", "inline"), flags: []string{"--json", "--json-stream-data"}, check: func(t *testing.T, r result) {
			if data, _ := at(decodeFile(t, out("inline.json")), "qpdf", 1, "obj:11 0 R", "stream", "data").(string); data == "" {
				t.Fatal("the stream of object 11 has no inline data")
			}
		}},
		{id: "json-stream-prefix", args: export("files.json", "--only", "qpdf", "--streams", "file", "--stream-prefix", out("streams/data")), flags: []string{"--json", "--json-stream-data", "--json-stream-prefix"}, check: func(t *testing.T, r result) {
			has(t, read(t, out("streams/data-11")), "(Page 1)", true)
		}},
		{id: "json-output", args: export("faithful.json", "--faithful"), flags: []string{"--json-output"}, check: func(t *testing.T, r result) {
			if v := decodeFile(t, out("faithful.json")); len(v) != 1 || v["qpdf"] == nil {
				t.Fatalf("got the keys of %v, want qpdf alone", v)
			}
		}},
		{id: "test-json-schema", args: export("checked.json", "--check-schema"), flags: []string{"--json", "--test-json-schema"}, check: func(t *testing.T, r result) {
			equal(t, result{data: decodeFile(t, out("checked.json"))}, 2, "version")
		}},
		{id: "json-input", args: []string{"json", "import", out("faithful.json"), "-o", out("back.pdf")}, flags: []string{"--json-input"}, check: func(t *testing.T, r result) {
			if n := pages(t, dir, out("back.pdf")); n != 3 {
				t.Fatalf("the imported PDF has %d pages, want 3", n)
			}
		}},
		{id: "update-from-json", args: []string{"json", "update", f["other.pdf"], "--from", out("patch.json"), "-o", out("patched.pdf")}, flags: []string{"--update-from-json"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("patched.pdf"), "1"), "/Lang (fr)", true)
		}},
	})
}
