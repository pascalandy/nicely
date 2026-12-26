package client

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"
)

// Use observed CSV, independent of the client's format classification.
func TestObservedFormats(t *testing.T) {
	raw, err := os.ReadFile("../sources/number-formats.tsv")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for line := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "epoch") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			t.Fatal(line)
		}
		count++
		id := "170"
		var escaped strings.Builder
		if fields[1] == "builtin:46" {
			id = "46"
		} else if err := xml.EscapeText(&escaped, []byte(fields[1])); err != nil {
			t.Fatal(err)
		}
		style := readStyles([]byte(`<styleSheet><numFmts><numFmt numFmtId="170" formatCode="` + escaped.String() + `"/></numFmts><cellXfs><xf numFmtId="` + id + `"/></cellXfs></styleSheet>`))
		var loss Losses
		loss.compare(nil, fields[0], cellCheck{ref: "A1", value: fields[2], kind: "n", style: style[0]}, fields[3])
		if loss.Changed != 0 || loss.Rounded+loss.Durations > 1 || (loss.Rounded == 1) != (fields[4] == "rounded") || (loss.Durations == 1) != (fields[4] == "wrapped") {
			t.Errorf("%s: %+v", line, loss)
		}
	}
	if count < 40 {
		t.Fatal(count)
	}
	t.Logf("%d observed format/value pairs", count)
}

func TestStringCacheAndNewlines(t *testing.T) {
	const data = `<worksheet><sheetData><row r="1">
 <c r="A1" t="str"><f>IF(1,"","x")</f><v/></c>
 <c r="B1" t="str"><f>IF(1,"","x")</f><v></v></c>
 <c r="C1" t="str"><f>1+1</f></c>
 <c r="D1"><f>1+1</f><v/></c>
 <c r="E1" t="inlineStr"><is><t>a_x000D_&#10;b</t></is></c>
 <c r="F1" t="str"><f>TEXT()</f><v>a_x000D_&#10;b</v></c>
 <c r="G1" t="s"><v>0</v></c>
 <c r="H1" t="str"><v>raw_x000D_mid</v></c>
 </row></sheetData></worksheet>`
	s := sheet{Name: "Strings"}
	if !s.inspect([]byte(data), []textValue{{Text: "a_x000D_\nb"}}, nil, nil) {
		t.Fatal("invalid fixture")
	}
	var loss Losses
	if !options(nil).validCSV([]byte(",,,,\"a\nb\",\"a\nb\",\"a\nb\",raw_x000D_mid\n"), []sheet{s}, &loss) {
		t.Fatal("invalid CSV")
	}
	if loss.Uncached != 2 || loss.Changed != 1 || strings.Join(loss.Examples, ",") != "uncached 'Strings'!C1,uncached 'Strings'!D1,changed 'Strings'!H1" {
		t.Fatal(loss)
	}
}

func TestMergeIntoEmptyString(t *testing.T) {
	var loss Losses
	loss.compare(options{"merge": "true"}, "S1", cellCheck{kind: "s", ref: "B1"}, "TopLeft")
	if loss.Changed != 0 {
		t.Fatal(loss)
	}
}
