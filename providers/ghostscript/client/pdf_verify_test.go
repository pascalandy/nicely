package client

import (
	"fmt"
	"strings"
	"testing"
)

func makeMinimalValidPDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.5\n")
	off1 := b.Len()
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := b.Len()
	b.WriteString("2 0 obj\n<< /Type /Pages /Kids [ 3 0 R ] /Count 1 >>\nendobj\n")
	off3 := b.Len()
	b.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>\nendobj\n")
	xrefOff := b.Len()
	fmt.Fprintf(&b, "xref\n0 4\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n", off1, off2, off3)
	fmt.Fprintf(&b, "trailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return []byte(b.String())
}

func makeEmptyPagesKidPDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.5\n")
	off1 := b.Len()
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := b.Len()
	b.WriteString("2 0 obj\n<< /Type /Pages /Kids [ 3 0 R ] /Count 1 >>\nendobj\n")
	off3 := b.Len()
	b.WriteString("3 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n")
	xrefOff := b.Len()
	fmt.Fprintf(&b, "xref\n0 4\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n", off1, off2, off3)
	fmt.Fprintf(&b, "trailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return []byte(b.String())
}

func makeTruncatedStreamPDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.5\n")
	off1 := b.Len()
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := b.Len()
	b.WriteString("2 0 obj\n<< /Type /Pages /Kids [ 3 0 R ] /Count 1 >>\nendobj\n")
	off3 := b.Len()
	b.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R >>\nendobj\n")
	off4 := b.Len()
	b.WriteString("4 0 obj\n<< /Length 1000 >>\nstream\n0123456789\nendstream\nendobj\n")
	xrefOff := b.Len()
	fmt.Fprintf(&b, "xref\n0 5\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n", off1, off2, off3, off4)
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return []byte(b.String())
}

func makeUnresolvedLengthPDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.5\n")
	off1 := b.Len()
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	off2 := b.Len()
	b.WriteString("2 0 obj\n<< /Type /Pages /Kids [ 3 0 R ] /Count 1 >>\nendobj\n")
	off3 := b.Len()
	b.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R >>\nendobj\n")
	off4 := b.Len()
	b.WriteString("4 0 obj\n<< /Length 99 0 R >>\nstream\n0123456789\nendstream\nendobj\n")
	xrefOff := b.Len()
	fmt.Fprintf(&b, "xref\n0 5\n0000000000 65535 f \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n%010d 00000 n \n", off1, off2, off3, off4)
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return []byte(b.String())
}

func TestVerifyPDF(t *testing.T) {
	complete := makeMinimalValidPDF()
	if err := verifyPDF(complete); err != nil {
		t.Fatalf("complete PDF: %v", err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"missing trailer", complete[:len(complete)-7]},
		{"no xref", []byte("%PDF-1.4\n%%EOF\n")},
		{"zero startxref", []byte("%PDF-1.4\nstartxref\n0\n%%EOF\n")},
		{"empty /Pages kid", makeEmptyPagesKidPDF()},
		{"truncated stream /Length mismatch", makeTruncatedStreamPDF()},
		{"unresolved indirect /Length", makeUnresolvedLengthPDF()},
		{"non-PDF", []byte("not a pdf")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := verifyPDF(tc.data); err == nil {
				t.Fatalf("%s passed verifyPDF", tc.name)
			}
		})
	}
}

func TestExtractObjStmOverflowAndIndirectLength(t *testing.T) {
	overflowN := []byte("<< /Type /ObjStm /N 9999999999999999999 /First 4 /Length 6 >>\nstream\n1 0 42\nendstream")
	if _, err := extractObjStmObjects(overflowN, len(overflowN), nil, overflowN); err == nil {
		t.Fatal("overflow /N accepted")
	}
	overflowOff := []byte("<< /Type /ObjStm /N 1 /First 24 /Length 26 >>\nstream\n1 9223372036854775807 42\nendstream")
	if _, err := extractObjStmObjects(overflowOff, len(overflowOff), nil, overflowOff); err == nil {
		t.Fatal("overflow offset accepted")
	}
	// Indirect /Length 2 0 R must resolve from objs instead of matching direct "2".
	pdf := "%PDF-1.5\n"
	o1 := len(pdf)
	stmPayload := "3 0 42"
	pdf += fmt.Sprintf("1 0 obj\n<< /Type /ObjStm /N 1 /First 4 /Length 2 0 R >>\nstream\n%s\nendstream\nendobj\n", stmPayload)
	o2 := len(pdf)
	pdf += fmt.Sprintf("2 0 obj\n%d\nendobj\n", len(stmPayload))
	objs := map[pdfObjKey]int{{num: 1, gen: 0}: o1, {num: 2, gen: 0}: o2}
	body, err := readPDFObjectBody([]byte(pdf), len(pdf), pdfObjKey{num: 1, gen: 0}, o1)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := extractObjStmObjects([]byte(pdf), len(pdf), objs, body)
	if err != nil || len(entries) != 1 || entries[0].num != 3 || string(entries[0].body) != "42" {
		t.Fatalf("indirect /Length ObjStm = %+v, err=%v", entries, err)
	}
}
