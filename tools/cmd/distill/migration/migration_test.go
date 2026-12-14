package migration

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

// After conversion, replay the preserved snapshot instead of the mutable record.
func snapshot(t *testing.T, name string) fstest.MapFS {
	t.Helper()
	parent := os.Getenv("NCLY_DISTILL_BASELINE")
	if parent == "" {
		parent = "../../../../providers"
	}
	dir := os.DirFS(filepath.Join(parent, name))
	input := fstest.MapFS{}
	paths, err := fs.Glob(dir, "*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	source := "progress.toml"
	if _, err := fs.Stat(dir, "source-progress.toml"); err == nil {
		source = "source-progress.toml"
	}
	for _, path := range append(paths, source) {
		data, err := fs.ReadFile(dir, path)
		if err != nil {
			t.Fatal(err)
		}
		if path == source {
			path = "progress.toml"
		}
		input[path] = &fstest.MapFile{Data: data}
	}
	return input
}

func TestBaseline(t *testing.T) {
	var claims, exclusions, braces, blanks, candidates int
	for _, tc := range []struct {
		name             string
		tested, excluded int
	}{
		{"autoeditor", 36, 20},
		{"editly", 19, 4},
		{"ffmpeg", 91, 32},
		{"handbrake", 43, 3},
		{"mpv", 67, 8},
		{"qpdf", 67, 12},
		{"subliminal", 2, 1},
	} {
		input := snapshot(t, tc.name)
		raw := bytes.Clone(input["progress.toml"].Data)
		out, err := Convert(tc.name, input)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Convert(tc.name, input)
		if err != nil || !reflect.DeepEqual(out, again) || !bytes.Equal(raw, out["source-progress.toml"]) {
			t.Fatalf("%s: unstable conversion or history loss: %v", tc.name, err)
		}
		files := fstest.MapFS{}
		for file, data := range out {
			files[file] = &fstest.MapFile{Data: data}
			t.Log(tc.name, file, len(data))
		}
		pin := strings.TrimSpace(string(out["selection.sha256"]))
		frozen, ds := selection.Freeze(files, pin)
		if len(ds) != 0 {
			t.Fatal(ds)
		}
		p, ds := records.DecodeProgress("progress.toml", out["progress.toml"])
		if len(ds) != 0 {
			t.Fatal(ds)
		}
		check, ds := frozen.Check(p, 0)
		if len(ds) != 0 || check.Expected != tc.tested || len(check.Missing) != tc.tested || check.Tested != 0 || len(check.Excluded) != tc.excluded {
			t.Fatalf("%s: %+v %v", tc.name, check, ds)
		}
		files["source-progress.toml"].Data = append(bytes.Clone(raw), '\n')
		if _, ds := selection.Freeze(files, pin); len(ds) == 0 {
			t.Fatal("accepted changed historical source")
		}
		old, _ := records.DecodeProgress("progress.toml", raw)
		var report []entry
		if err := json.Unmarshal(out["migration.json"], &report); err != nil || len(report) != len(old.Jobs) || len(p.Jobs) != len(report) || p.Skill != old.Skill {
			t.Fatalf("%s: missing history: %v", tc.name, err)
		}
		kinds := map[string]int{}
		for i, row := range report {
			job := old.Jobs[i]
			if row.Job != job.ID || row.Pointer != job.Evidence || row.Status != job.Status {
				t.Fatal("wrong original claim", row)
			}
			kinds[row.Kind]++
			if job.Status == "out-of-scope" {
				exclusions++
				if row.Action != "excluded" || row.Reason != job.Reason {
					t.Fatal(row)
				}
			} else {
				claims++
				if row.Action != "retest" || row.SHA256 == "" || (row.Kind == "candidate") != (row.Assertion == job.ID && row.Test != "" && row.AssertionSHA256 != "") {
					t.Fatal(row)
				}
				job.Status, job.ToolVersion, job.Evidence = "implemented", "", ""
			}
			if !reflect.DeepEqual(job, p.Jobs[i]) {
				t.Fatal("unexpected progress change", job.ID)
			}
			if tc.name == "handbrake" && row.Kind == "brace" {
				braces++
			}
			if tc.name == "mpv" && job.ID == "inspect-media" && row.Kind == "blank" {
				blanks++
			}
		}
		candidates += kinds["candidate"]
		t.Log(tc.name, kinds)
	}
	if claims != 325 || exclusions != 80 || braces != 14 || blanks != 1 || candidates != 254 {
		t.Fatal(claims, exclusions, braces, blanks, candidates)
	}
}

func TestChangedSource(t *testing.T) {
	input := snapshot(t, "qpdf")
	original := bytes.Clone(input["progress.toml"].Data)
	read := func() entry {
		t.Helper()
		out, err := Convert("qpdf", input)
		if err != nil {
			t.Fatal(err)
		}
		var rows []entry
		if err := json.Unmarshal(out["migration.json"], &rows); err != nil {
			t.Fatal(err)
		}
		return rows[0]
	}
	before := read()
	file := input["live_inspect_test.go"]
	file.Data = append([]byte("\n"), file.Data...)
	after := read()
	if before.Test != "TestLiveCheck" || before.Assertion != "check" || after.SHA256 == before.SHA256 || after.Assertion != "" || after.Action != "retest" {
		t.Fatal(before, after)
	}
	moved := inspect("qpdf", input, records.Job{ID: "check", Evidence: "providers/qpdf/live_inspect_test.go:15"})
	if moved.AssertionSHA256 != before.AssertionSHA256 || moved.Assertion != before.Assertion || moved.Action != "retest" {
		t.Fatal("lost candidate identity after moving the assertion", moved)
	}
	input["progress.toml"].Data = append(bytes.Clone(original), '\n')
	if out, err := Convert("qpdf", input); err == nil || out != nil || !bytes.Equal(input["progress.toml"].Data, append(original, '\n')) {
		t.Fatal("changed snapshot returned output or was overwritten")
	}
}
