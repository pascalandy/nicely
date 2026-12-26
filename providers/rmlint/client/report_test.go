package client

import (
	"errors"
	"strings"
	"testing"
)

func TestReports(t *testing.T) {
	const pair = `[{"description":"rmlint json-dump of lint files","checksum_type":"paranoid"},
 {"type":"duplicate_file","path":"a","checksum":"abc","size":3,"is_original":true,"twins":2},
 {"type":"duplicate_file","path":"b","checksum":"abc","size":3,"is_original":false,"twins":2},
 {"progress":100,"aborted":false,"duplicates":1,"duplicate_sets":1}]`
	const csv = "type,path,size,checksum\nduplicate_file,\"a\",3,abc\nduplicate_file,\"b\",3,abc\n"
	r, err := decode(strings.NewReader(pair), "compare")
	if err != nil || !r.Paranoid || r.Originals != 1 || r.verifyCSV(strings.NewReader(csv)) != nil {
		t.Fatal(r, err)
	}
	for _, bad := range []string{pair[:len(pair)-2], pair + "[]", strings.Replace(pair, "abc", "xyz", 1), strings.Replace(pair, "100", "95", 1), strings.Replace(pair, "paranoid", "other", 1)} {
		if _, err := decode(strings.NewReader(bad), "compare"); err == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{csv[:len(csv)-3], csv + "extra", strings.Replace(csv, ",3,", ",4,", 1)} {
		if r.verifyCSV(strings.NewReader(bad)) == nil {
			t.Fatal(bad)
		}
	}
}

func TestHardLinks(t *testing.T) {
	const pair = `[{"description":"rmlint json-dump of lint files","checksum_type":"blake2b"},
 {"type":"duplicate_file","path":"a","size":3,"inode":7,"disk_id":1,"is_original":true,"twins":2},
 {"type":"duplicate_file","path":"b","size":3,"inode":7,"disk_id":1,"is_original":false,"twins":2},
 {"progress":100,"aborted":false,"duplicates":1,"duplicate_sets":1}]`
	r, err := decode(strings.NewReader(pair), "csv")
	if err != nil || len(r.Rows) != 2 || r.verifyCSV(strings.NewReader("type,path,size,checksum\nduplicate_file,\"a\",3,\nduplicate_file,\"b\",3,\n")) != nil {
		t.Fatal(r, err)
	}
	for _, bad := range []string{strings.Replace(pair, `"inode":7`, `"inode":8`, 1), strings.Replace(pair, `"disk_id":1`, `"disk_id":2`, 1), strings.ReplaceAll(pair, `"inode":7,`, "")} {
		if _, err := decode(strings.NewReader(bad), "csv"); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestCSVNames(t *testing.T) {
	size := int64(3)
	for name, raw := range map[string]string{"a\r\nb": "a\r\nb", "q\"x": "q\"\"x", "\uFFFD1": "\xff1", "c,d\n": "c,d\n"} {
		r := Report{Rows: []row{{Type: "duplicate_file", Path: name, Size: &size, Checksum: "abc"}}}
		if err := r.verifyCSV(strings.NewReader("type,path,size,checksum\nduplicate_file,\"" + raw + "\",3,abc\n")); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestStderr(t *testing.T) {
	const text = "WARNING: Loading a.json failed.\nERROR: No valid .json files given, aborting.\n"
	if err := mapStderr("replay", text); !errors.Is(err, ErrInput) {
		t.Error(err)
	}
	if err := mapStderr("duplicates", text); !errors.Is(err, errReport) {
		t.Error(err)
	}
	if err := mapStderr("replay", "other"); !errors.Is(err, errReport) {
		t.Error(err)
	}
}
