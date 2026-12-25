package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseLanguages(t *testing.T) {
	res, err := parseLanguages([]byte("List of available languages in \"/usr/share/tessdata/\" (2):\neng\nosd\n"))
	if err != nil || !reflect.DeepEqual(res.Languages, []string{"eng", "osd"}) {
		t.Fatalf("got %+v, %v", res, err)
	}
	for _, drifted := range []string{
		"",
		"wrong header\neng\n",
		"List of available languages in x:\neng\n",
		"List of available languages in x (0):\n",
		"List of available languages in x (2):\neng\n",
		"List of available languages in x (1):\nfr a\n",
	} {
		if _, err := parseLanguages([]byte(drifted)); err == nil {
			t.Fatalf("drifted output accepted: %q", drifted)
		}
	}
}

func TestParseRows(t *testing.T) {
	n, err := parseRows([]byte("Tesseract parameters:\nname\t1\tdesc\nother\t0\tdesc\n"), "Tesseract parameters:", true, 1)
	if err != nil || n != 2 {
		t.Fatalf("parameters: %d, %v", n, err)
	}
	if _, err := parseRows([]byte("Tesseract parameters:\n"), "Tesseract parameters:", true, 1); err == nil {
		t.Fatal("header-only parameters listing was accepted")
	}
	if _, err := parseRows([]byte("Tesseract parameters:\nbare line\n"), "Tesseract parameters:", true, 1); err == nil {
		t.Fatal("a parameter row without a tab was accepted")
	}
	n, err = parseRows([]byte("Tesseract fonts table:\n"), "Tesseract fonts table:", false, 0)
	if err != nil || n != 0 {
		t.Fatalf("fonts: %d, %v", n, err)
	}
	if _, err := parseRows([]byte("other header\n"), "Tesseract fonts table:", false, 0); err == nil {
		t.Fatal("a changed header was accepted")
	}
}

func TestMapStderr(t *testing.T) {
	for _, tc := range []struct {
		stderr string
		want   error
	}{
		{"Failed loading language 'fra'", &LanguageUnavailableError{}},
		{"Image file not an image cannot be read!", &InvalidImageError{}},
		{"Error, cannot read input file a.png: No such file or directory", &FileNotFoundError{}},
		{"something new", &RuntimeError{}},
	} {
		err := mapStderr("a.png", []byte(tc.stderr))
		if reflect.TypeOf(err) != reflect.TypeOf(tc.want) {
			t.Fatalf("%q mapped to %T, want %T", tc.stderr, err, tc.want)
		}
	}
}

func TestValidateOptions(t *testing.T) {
	for _, tc := range []struct {
		lang string
		psm  int
		ok   bool
	}{
		{"eng", 3, true},
		{"eng+osd", 8, true},
		{"chi_sim", 1, true},
		{"-eng", 3, false},
		{"eng+", 3, false},
		{"", 3, false},
		{"eng", 0, false},
		{"eng", 2, false},
		{"eng", 14, false},
	} {
		err := ValidateOptions(tc.lang, tc.psm)
		if (err == nil) != tc.ok {
			t.Fatalf("ValidateOptions(%q, %d) = %v", tc.lang, tc.psm, err)
		}
	}
}

func TestOCRArgsKeepOptionsBeforeConfig(t *testing.T) {
	got := ocrArgs(OCRRequest{Input: "scan.png", Lang: "eng", PSM: 3, Format: FormatPDF})
	want := []string{"scan.png", "stdout", "-l", "eng", "--psm", "3", "pdf"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	text := ocrArgs(OCRRequest{Input: "scan.png", Lang: "eng", PSM: 8, Format: FormatText})
	if !reflect.DeepEqual(text, []string{"scan.png", "stdout", "-l", "eng", "--psm", "8"}) {
		t.Fatalf("text args: %q", text)
	}
}

func TestStagedArgProtectsNames(t *testing.T) {
	for in, want := range map[string]string{
		"-dash.png": "./-dash.png",
		"stdin":     "./stdin",
		"stdout":    "./stdout",
		"scan.png":  "scan.png",
	} {
		if got := stagedArg(in); got != want {
			t.Fatalf("stagedArg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckInputRefusesImageListsByNameAndMagic(t *testing.T) {
	dir := t.TempDir()
	listTxt := filepath.Join(dir, "list.txt")
	listPng := filepath.Join(dir, "list.png")
	linkPng := filepath.Join(dir, "list-alias.png")
	realPng := filepath.Join(dir, "real.png")
	for p, b := range map[string][]byte{
		listTxt: []byte("real.png\n"),
		listPng: []byte("real.png\n"),
		realPng: {0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0},
	} {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(listPng, linkPng); err != nil {
		t.Fatal(err)
	}
	var usage *UsageError
	if err := checkInput(listTxt); !errors.As(err, &usage) || usage.HintKey != "list_input" {
		t.Fatalf("list.txt got %v", err)
	}
	for _, disguised := range []string{listPng, linkPng} {
		var invalid *InvalidImageError
		if err := checkInput(disguised); !errors.As(err, &invalid) {
			t.Fatalf("%s expected InvalidImageError, got %v", disguised, err)
		}
	}
	if err := checkInput(realPng); err != nil {
		t.Fatalf("valid PNG header rejected: %v", err)
	}
}

func makeValidMinimalPDF() string {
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
	return b.String()
}

func makeEmptyPagesKidPDF() string {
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
	return b.String()
}

// makeStreamPDF returns a PDF of one page whose content is the given stream object.
func makeStreamPDF(stream string) string {
	var b strings.Builder
	b.WriteString("%PDF-1.5\n")
	var offsets []int
	for i, object := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [ 3 0 R ] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Contents 4 0 R >>",
		stream,
	} {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xrefOff := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return b.String()
}

func TestVerifyOutputValidatesStructuredFormats(t *testing.T) {
	validPDF := makeValidMinimalPDF()
	emptyPagesKidPDF := makeEmptyPagesKidPDF()
	brokenXrefHead := "%PDF-1.5\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Page >>\nendobj\n"
	brokenXrefPDF := fmt.Sprintf("%sxref\n0 3\ntrailer\n<< /Size 3 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", brokenXrefHead, len(brokenXrefHead))
	validTSV := tsvHeader + "\n1\t1\t0\t0\t0\t0\t0\t0\t640\t140\t-1\t\n5\t1\t1\t1\t1\t1\t29\t56\t176\t40\t92.8\tHELLO\n"
	for _, tc := range []struct {
		name   string
		format Format
		data   string
		ok     bool
	}{
		{"valid text", FormatText, "HELLO WORLD\n", true},
		{"empty text", FormatText, "", false},
		{"blank whitespace text", FormatText, " \n\t ", false},
		{"valid hOCR", FormatHOCR, `<?xml version="1.0"?><html><body><div class="ocr_page">HELLO</div></body></html>`, true},
		{"malformed hOCR XML", FormatHOCR, `<?xml version="1.0"?><html><broken></html>`, false},
		{"hOCR missing ocr_page", FormatHOCR, `<?xml version="1.0"?><html><body>no page</body></html>`, false},
		{"valid ALTO", FormatALTO, `<?xml version="1.0"?><alto><Layout><Page WIDTH="10" HEIGHT="10"/></Layout></alto>`, true},
		{"malformed ALTO XML", FormatALTO, `<?xml version="1.0"?><alto><broken></alto>`, false},
		{"ALTO missing Layout", FormatALTO, `<?xml version="1.0"?><alto><Page/></alto>`, false},
		{"valid TSV", FormatTSV, validTSV, true},
		{"header-only TSV", FormatTSV, "level\tpage_num\n", false},
		{"short-column TSV", FormatTSV, tsvHeader + "\n1\t1\n", false},
		{"valid PDF", FormatPDF, validPDF, true},
		{"shell PDF", FormatPDF, "%PDF-1.5\n%%EOF\n", false},
		{"incomplete xref PDF", FormatPDF, brokenXrefPDF, false},
		{"empty /Pages kid PDF", FormatPDF, emptyPagesKidPDF, false},
		{"PDF with a stream", FormatPDF, makeStreamPDF("<< /Length 5 >>\nstream\nBT ET\nendstream"), true},
		{"PDF with an unreadable Flate stream", FormatPDF, makeStreamPDF("<< /Length 5 /Filter /FlateDecode >>\nstream\nabcde\nendstream"), false},
		{"PDF with a stream shorter than its length", FormatPDF, makeStreamPDF("<< /Length 500 >>\nstream\nBT ET\nendstream"), false},
		{"bad startxref PDF", FormatPDF, "%PDF-1.5\n/Type /Catalog /Type /Page\nxref\ntrailer\nstartxref\n99999\n%%EOF\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyOutput(tc.format, strings.NewReader(tc.data))
			if (err == nil) != tc.ok {
				t.Fatalf("verifyOutput(%s) = %v, want ok=%v", tc.format, err, tc.ok)
			}
		})
	}
}
