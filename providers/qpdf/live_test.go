package qpdf

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLiveJSON(t *testing.T) {
	l := newLive(t)
	file := l.write("export.json", "--export-json", "--json-stream-data", "inline")
	data, err := os.ReadFile(file)
	if err != nil || !json.Valid(data) {
		t.Fatalf("invalid export %v", err)
	}
	args := []string{"qpdf", "pdf", "write", "--input", file, "--json-input", "--output", l.path("imported.pdf")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("imported.pdf"), 3)
	var update map[string]json.RawMessage
	var table []json.RawMessage
	var changes map[string]map[string]json.RawMessage
	var page map[string]json.RawMessage
	if json.Unmarshal(data, &update) != nil || json.Unmarshal(update["qpdf"], &table) != nil || len(table) != 2 || json.Unmarshal(table[1], &changes) != nil || json.Unmarshal(changes["obj:3 0 R"]["value"], &page) != nil {
		t.Fatal("invalid update fixture")
	}
	page["/Rotate"] = json.RawMessage("180")
	changes["obj:3 0 R"]["value"], err = json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	table[1], err = json.Marshal(changes)
	if err != nil {
		t.Fatal(err)
	}
	update["qpdf"], err = json.Marshal(table)
	if err != nil {
		t.Fatal(err)
	}
	updateData, err := json.Marshal(update)
	if err != nil {
		t.Fatal(err)
	}
	updated := l.write("updated.pdf", "--update-from-json", l.file("update.json", updateData))
	angles, _ := pdfStructure(l, updated)
	if !slices.Equal(angles, []int{180, 0, 0}) {
		t.Fatalf("JSON update was lost %v", angles)
	}
	args = []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output-dir", l.path("streams"), "--export-json", "--json-stream-data", "file"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	files, err := filepath.Glob(l.path("streams/stream-*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no streams %v %v", files, err)
	}
	args = []string{"qpdf", "pdf", "write", "--input", l.path("streams/document.json"), "--json-input", "--output", l.path("streams-imported.pdf")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("streams-imported.pdf"), 3)
	inspection := l.call(0, "qpdf", "pdf", "inspect", "--input", l.path("source.pdf"), "--key", "qpdf", "--object", "trailer")
	if !bytes.Contains(inspection, []byte(`"trailer"`)) || bytes.Contains(inspection, []byte(`"obj:3 0 R"`)) {
		t.Fatal("inspection object filter returned the wrong objects")
	}
	filtered := l.write("filtered.json", "--export-json", "--json-key", "qpdf", "--json-object", "trailer", "--json-stream-data", "none")
	filteredData, err := os.ReadFile(filtered)
	if err != nil {
		t.Fatal(err)
	}
	var selected struct {
		QPDF []json.RawMessage `json:"qpdf"`
	}
	if json.Unmarshal(filteredData, &selected) != nil || len(selected.QPDF) != 2 {
		t.Fatal("invalid filtered JSON")
	}
	var objects map[string]json.RawMessage
	if json.Unmarshal(selected.QPDF[1], &objects) != nil || len(objects) != 1 {
		t.Fatal("object filter returned extra objects")
	}
	if _, ok := objects["trailer"]; !ok {
		t.Fatal("object filter omitted the trailer")
	}
}

func TestLiveFailures(t *testing.T) {
	l := newLive(t)
	assert := func(code string, exit int, args ...string) {
		t.Helper()
		data := l.call(exit, args...)
		lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
		var answer struct {
			Errors []struct {
				Code string `json:"code"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(lines[len(lines)-1], &answer); err != nil || len(answer.Errors) == 0 || answer.Errors[0].Code != code {
			t.Fatalf("expected %s: %s", code, data)
		}
	}
	assert("USAGE_INVALID", 2, "qpdf", "pdf", "count", "--input", l.path("missing.pdf"))
	assert("USAGE_INVALID", 2, "qpdf", "pdf", "object", "--input", l.path("source.pdf"), "--object", "invalid")
	assert("USAGE_INVALID", 2, "qpdf", "pdf", "inspect", "--input", l.path("source.pdf"), "--object", "-1")
	bad := l.file("bad.pdf", []byte("not a pdf"))
	assert("QPDF_FAILED", 1, "qpdf", "pdf", "count", "--input", bad)
	assert("CONFIRMATION_REQUIRED", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("source.pdf"))
	assert("CONFIRMATION_REQUIRED", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("remove.pdf"), "--remove-info")
	assert("USAGE_INVALID", 2, "qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", l.path("bad-range.pdf"), "--compression-level", "10")
	assert("QPDF_ATTACHMENT_MISSING", 1, "qpdf", "attachment", "extract", "--input", l.path("source.pdf"), "--key", "absent", "--output", l.path("absent.txt"))
	file := l.write("locked.pdf", "--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"))
	wrong := l.file("wrong.txt", []byte("invalid\n"))
	assert("QPDF_PASSWORD_REJECTED", 1, "qpdf", "pdf", "count", "--input", file, "--password-file", wrong)
	damaged, err := os.ReadFile(l.path("source.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	damaged = bytes.Replace(damaged, []byte("startxref\n"), []byte("startxref\n999999"), 1)
	damagedFile := l.file("damaged.pdf", damaged)
	assert("QPDF_WARNINGS", 1, "qpdf", "pdf", "count", "--input", damagedFile)
	args := []string{"qpdf", "pdf", "write", "--input", damagedFile, "--output", l.path("recovered.pdf"), "--warning-exit-0", "--no-warn"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("recovered.pdf"), 3)
}
