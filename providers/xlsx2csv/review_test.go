package xlsx2csv

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestOptions(t *testing.T) {
	tool(t, "")
	d := t.TempDir()
	in := writeFile(t, d+"/in", book(t))
	for k, f := range map[string]flags{
		"include": {"include": "a"}, "exclude": {"exclude": "b"}, "visible": {"visible": "true"},
		"both": {"name": "One", "sheet": "1"}, "every": {"name": "One", "all": "true"},
		"time": {"time": "%?"}, "float": {"float": "%q"}, "zero": {"sheet": "0"}, "word": {"sheet": "foo"},
		"range": {"sheet": "99"}, "anchor": {"all": "true", "include": "ne"}, "quoting": {"quoting": "invalid"},
		"stdin": {}, "stdout": {},
	} {
		t.Run(k, func(t *testing.T) {
			src, out := in, d+"/out"
			if k == "stdin" {
				src = "-"
			}
			if k == "stdout" {
				out = "-"
			}
			code := contract.UsageInvalid
			if k == "range" || k == "anchor" {
				code = "XLSX2CSV_SHEET_MISSING"
			}
			providertest.Refuses(t, Provider, newCall(t, f, nil, src, out), contract.Verdict{Lead: code, Exit: 2}, d)
		})
	}
}

func TestReviewRefusals(t *testing.T) {
	raw := book(t)
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	part, err := w.Create("xl/workbook.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte("<!DOCTYPE workbook><workbook/>")); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"local-crc", "local-compressed", "local-size", "both-sizes", "dtd", "empty", "single", "input-limit", "csv-limit", "short-row", "extra-row"} {
		t.Run(n, func(t *testing.T) {
			d := t.TempDir()
			f := flags{}
			script := ""
			input := []byte(raw)
			want := contract.Verdict{Lead: "XLSX2CSV_INPUT_INVALID", Exit: 2}
			switch n {
			case "local-crc":
				input[14] ^= 1
			case "local-compressed":
				input[18] ^= 1
			case "local-size":
				input[22] ^= 1
			case "both-sizes":
				at := bytes.Index(input, []byte("PK\x01\x02"))
				for _, i := range []int{18, at + 20} {
					binary.LittleEndian.PutUint32(input[i:], binary.LittleEndian.Uint32(input[i:])+1)
				}
			case "dtd":
				input = b.Bytes()
			case "empty":
				input = []byte(fixture(t, "hidden.xlsx"))
				f["name"] = "vide"
				script = "exit 0"
				want.Lead = "XLSX2CSV_SHEET_EMPTY"
			case "single":
				f["quoting"] = "none"
				script = "echo '_csv.Error: single empty field record must be quoted' >&2; exit 1"
			case "csv-limit":
				script = "exec /usr/bin/head -c 67108866 /dev/zero"
			case "short-row", "extra-row":
				script = "echo One"
				if n == "short-row" {
					script += "; exit 0"
				}
				want = contract.Verdict{Lead: contract.Runtime, Exit: 1}
			}
			tool(t, script)
			in := writeFile(t, d+"/in", string(input))
			if n == "input-limit" {
				if err := os.Truncate(in, 67108865); err != nil {
					t.Fatal(err)
				}
			}
			providertest.Refuses(t, Provider, newCall(t, f, nil, in, d+"/out"), want, d)
		})
	}
}

func TestPrivatePreview(t *testing.T) {
	tool(t, `[ -z "$PYTHONPATH$PYTHONHOME$PYTHONVERBOSE" ] && [ "$PYTHONNOUSERSITE" = 1 ] || exit 3`)
	for _, key := range []string{"PYTHONPATH", "PYTHONHOME", "PYTHONVERBOSE"} {
		t.Setenv(key, "bad")
	}
	d := t.TempDir()
	in := writeFile(t, d+"/in", book(t))
	when := time.Unix(100, 0)
	if err := os.Chtimes(d, when, when); err != nil {
		t.Fatal(err)
	}
	v, _ := run(t, newCall(t, flags{"dry-run": "true"}, nil, in, d+"/out"))
	info, err := os.Stat(d)
	if err != nil || !info.ModTime().Equal(when) || v.Exit != 0 {
		t.Fatal(info, v, err)
	}
}

func TestDifferenceIsReported(t *testing.T) {
	tool(t, "echo 'Other,,01-01-24,12:00,1.25'; exit 0")
	d := t.TempDir()
	v, data := run(t, newCall(t, nil, nil, writeFile(t, d+"/in", book(t)), d+"/out"))
	if v.Exit != 0 || data["changed_cells"] != 1 || !strings.Contains(data["examples"].([]string)[0], "One'!A1") {
		t.Fatal(v, data)
	}
}
