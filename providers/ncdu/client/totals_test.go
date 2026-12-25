package client

import (
	"math"
	"strings"
	"testing"
)

const head = `[1,2,{"progname":"ncdu"},`

func TestReadTotals(t *testing.T) {
	deep := strings.Repeat(`[{"name":"d"},`, 5_000) + `{"name":"f"}` + strings.Repeat("]", 5_000)
	for _, tc := range []struct {
		name, in string
		want     Totals
	}{
		{"empty folder", head + `[{"name":"/x"}]]`, Totals{Root: "/x", Folders: 1}},
		{
			"nested sizes", head + `[{"name":"/x","dsize":10,"asize":99},[{"name":"s","dsize":20,"asize":99},{"name":"a","asize":3,"dsize":40}],{"name":"b","asize":4}]]` + "\n",
			Totals{Root: "/x", Files: 2, Folders: 2, DiskBytes: 70, FileBytes: 7},
		},
		{
			"hard links count once per device", head + `[{"name":"/x","dev":1},{"name":"a","asize":5,"dsize":8,"ino":7,"nlink":3},[{"name":"s"},{"name":"b","asize":5,"dsize":8,"ino":7,"nlink":3}],[{"name":"o","dev":2},{"name":"c","asize":5,"dsize":8,"ino":7,"nlink":3}]]]`,
			Totals{Root: "/x", Files: 3, Folders: 3, DiskBytes: 16, FileBytes: 10},
		},
		{
			"hard links of ncdu 1.15", head + `[{"name":"/x","dev":1},{"name":"a","asize":5,"dsize":8,"ino":7,"hlnkc":true},{"name":"b","asize":5,"dsize":8,"ino":7,"hlnkc":true,"nlink":0},{"name":"c","asize":5,"dsize":8,"ino":7,"hlnkc":false}]]`,
			Totals{Root: "/x", Files: 3, Folders: 1, DiskBytes: 16, FileBytes: 10},
		},
		{
			"left out and unreadable", head + `[{"name":"/x"},{"name":"p","excluded":"pattern"},{"name":"o","excluded":"otherfs"},[{"name":"o2","excluded":"othfs"}],[{"name":"k","excluded":"kernfs"}],[{"name":"r","read_error":true}],{"name":"caf` + "\xe9" + `"}]]`,
			Totals{Root: "/x", Files: 1, Folders: 2, Excluded: 2, OtherFilesystems: 2, ReadErrors: 1, NonUTF8: 1},
		},
		{"extended", head + `[{"name":"/x","uid":1000,"mtime":-5,"new":[1]}]]`, Totals{Root: "/x", Folders: 1, Extended: true}},
		{"largest size", head + `[{"name":"/x"},{"name":"a","dsize":9223372036854775807},{"name":"b","dsize":1}]]`, Totals{Root: "/x", Files: 2, Folders: 1, DiskBytes: math.MaxInt64}},
		{"deep", head + deep + "]", Totals{Root: "d", Files: 1, Folders: 5_000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readTotals(strings.NewReader(tc.in))
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

func TestReadTotalsRefusesDrift(t *testing.T) {
	valid := head + `[{"name":"/x"},[{"name":"s"}],{"name":"a","asize":3}]]`
	if _, err := readTotals(strings.NewReader(valid)); err != nil {
		t.Fatal(err)
	}
	for i := range valid {
		if _, err := readTotals(strings.NewReader(valid[:i])); err == nil {
			t.Errorf("accepted the first %d bytes", i)
		}
	}
	for _, in := range []string{
		valid + "x", valid + " []", "{}", "null",
		`[2,0,{},[{"name":"/x"}]]`, `[1,2,null,[{"name":"/x"}]]`, `[1,2,{},{"name":"/x"}]`, `[1,2,{},[]]`,
		`[1,2,{},[[{"name":"/x"}]]]`, `[1,2,{},[{"asize":1}]]`, `[1,2,{},[{"name":""}]]`, `[1,2,{},[{"name":"/x"},3]]`,
		`[1,2,{},[{"name":"/x","asize":-1}]]`, `[1,2,{},[{"name":"/x","dsize":"4K"}]]`, `[1,2,{},[{"name":"/x"}],1]`,
	} {
		if _, err := readTotals(strings.NewReader(in)); err == nil {
			t.Errorf("accepted %s", in)
		}
	}
}
