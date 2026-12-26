package client

import (
	"strings"
	"testing"
)

func TestReports(t *testing.T) {
	const pair = `[{"description":"rmlint json-dump of lint files","checksum_type":"paranoid"},
 {"type":"duplicate_file","path":"a","checksum":"abc","size":3,"is_original":true,"twins":2},
 {"type":"duplicate_file","path":"b","checksum":"abc","size":3,"is_original":false,"twins":2},
 {"progress":100,"aborted":false,"duplicates":1,"duplicate_sets":1}]`
	const csv = "type,path,size,checksum\nduplicate_file,a,3,abc\nduplicate_file,b,3,abc\n"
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
