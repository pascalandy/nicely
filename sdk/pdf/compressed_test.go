package pdf

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// compressed builds a PDF 1.5 file as Ghostscript writes one, with a stream as its xref. The length
// of its content, object 5, lies in the object stream 6. cut removes bytes at the end of that stream.
func compressed(t *testing.T, cut int) []byte {
	t.Helper()
	packed := strings.Replace(flate(t, "5 0 5", cut), "<< ", "<< /Type /ObjStm /N 1 /First 4 ", 1)
	objects := slices.Concat(healthy[:3], []string{"<< /Length 5 0 R >>\nstream\nBT ET\nendstream", packed})
	var b, rows bytes.Buffer
	row := func(kind, value, index int) {
		rows.Write([]byte{byte(kind), byte(value >> 8), byte(value), byte(index)})
	}
	row(0, 0, 0)
	b.WriteString("%PDF-1.5\n")
	for i, number := range []int{1, 2, 3, 4, 6} {
		if number == 6 {
			row(2, 6, 0)
		}
		row(1, b.Len(), 0)
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", number, objects[i])
	}
	xref := b.Len()
	row(1, xref, 0)
	fmt.Fprintf(&b, "7 0 obj\n<< /Type /XRef /Size 8 /W [1 2 1] /Root 1 0 R /Length %d >>\nstream\n%s\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", rows.Len(), rows.Bytes(), xref)
	return b.Bytes()
}

func TestVerifyReadsCompressedObjects(t *testing.T) {
	complete := compressed(t, 0)
	if err := Verify(complete); err != nil {
		t.Fatalf("a complete PDF is refused: %v", err)
	}
	replace := func(old, replacement string) []byte {
		return bytes.Replace(complete, []byte(old), []byte(replacement), 1)
	}
	refuse(t, map[string]defect{
		"object stream cut": {compressed(t, 6), "ObjStm flate invalid"},
		"no root":           {replace("/Root 1 0 R", "/Root 9 0 R"), "/Root missing"},
		"short xref":        {replace("/Size 8", "/Size 9"), "length mismatch"},
		"wrong row width":   {replace("/W [1 2 1]", "/W [1 1 1]"), "length mismatch"},
		"huge size":         {replace("/Size 8", "/Size 4611686018427387912"), "length mismatch"},
		"huge index":        {replace("/Size 8", "/Size 8 /Index [0 9223372036854775807 0 9223372036854775807 0 10]"), "/Index range"},
		"short index":       {replace("/Size 8", "/Size 8 /Index [0 7]"), "does not cover"},
	})
}

func TestObjectStreamLimits(t *testing.T) {
	for want, body := range map[string]string{
		"invalid /N or /First": "<< /Type /ObjStm /N 9999999999999999999 /First 4 /Length 6 >>\nstream\n1 0 42\nendstream",
		"entry 0 invalid":      "<< /Type /ObjStm /N 1 /First 22 /Length 24 >>\nstream\n1 9223372036854775807 42\nendstream",
	} {
		if _, err := (&file{left: maxInflated}).objectStream([]byte(body)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("objectStream = %v, want a refusal with %q", err, want)
		}
	}
	// The object streams of a file share one limit.
	f := &file{left: 100}
	payload := "1 0 " + strings.Repeat(" ", 60)
	packed := []byte(strings.Replace(flate(t, payload, 0), "<< ", "<< /Type /ObjStm /N 1 /First 4 ", 1))
	if _, err := f.objectStream(packed); err != nil {
		t.Fatalf("the first stream is refused: %v", err)
	}
	if _, err := f.objectStream(packed); err == nil || !strings.Contains(err.Error(), "the file inflates more than") {
		t.Fatalf("the second stream passed the limit of the file: %v", err)
	}
}

// An indirect /Length 2 0 R reads the object 2, and never means a length of 2.
func TestObjectStreamReadsItsIndirectLength(t *testing.T) {
	pdf := "1 0 obj\n<< /Type /ObjStm /N 1 /First 4 /Length 2 0 R >>\nstream\n3 0 42\nendstream\nendobj\n"
	second := len(pdf)
	pdf += "2 0 obj\n6\nendobj\n"
	f := &file{data: []byte(pdf), objs: map[objKey]int{{num: 1}: 0, {num: 2}: second}, left: maxInflated}
	if err := f.bound(len(pdf)); err != nil {
		t.Fatal(err)
	}
	body, err := f.object(objKey{num: 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := f.objectStream(body)
	if err != nil || len(entries) != 1 || entries[0].num != 3 || string(entries[0].body) != "42" {
		t.Fatalf("object stream with an indirect /Length = %+v, err=%v", entries, err)
	}
}
