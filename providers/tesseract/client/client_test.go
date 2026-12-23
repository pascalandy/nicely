package client

import (
	"errors"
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
	for _, drifted := range []string{"", "wrong header\neng\n", "List of available languages in x:\nfr a\n"} {
		if _, err := parseLanguages([]byte(drifted)); err == nil {
			t.Fatalf("drifted output accepted: %q", drifted)
		}
	}
}

func TestParseRows(t *testing.T) {
	n, err := parseRows([]byte("Tesseract parameters:\nname\t1\tdesc\nother\t0\tdesc\n"), "Tesseract parameters:", true)
	if err != nil || n != 2 {
		t.Fatalf("parameters: %d, %v", n, err)
	}
	if _, err := parseRows([]byte("Tesseract parameters:\nbare line\n"), "Tesseract parameters:", true); err == nil {
		t.Fatal("a parameter row without a tab was accepted")
	}
	n, err = parseRows([]byte("Tesseract fonts table:\n"), "Tesseract fonts table:", false)
	if err != nil || n != 0 {
		t.Fatalf("fonts: %d, %v", n, err)
	}
	if _, err := parseRows([]byte("other header\n"), "Tesseract fonts table:", false); err == nil {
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

func TestCheckInputRefusesListName(t *testing.T) {
	dir := t.TempDir()
	list := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(list, []byte("scan.png\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var usage *UsageError
	if err := checkInput(list); !errors.As(err, &usage) || usage.HintKey != "list_input" {
		t.Fatalf("got %v", err)
	}
}

func TestVerifyOutputRejectsTruncation(t *testing.T) {
	for _, tc := range []struct {
		format Format
		data   string
		ok     bool
	}{
		{FormatText, "HELLO WORLD\n", true},
		{FormatText, "", false},
		{FormatHOCR, "<?xml version=\"1.0\"?>\n<html></html>\n", true},
		{FormatHOCR, "<?xml version=\"1.0\"?>\n<html>", false},
		{FormatALTO, "<?xml version=\"1.0\"?>\n<alto></alto>\n", true},
		{FormatALTO, "<?xml version=\"1.0\"?>\n<alto>", false},
		{FormatTSV, "level\tpage_num\n1\t1\n", true},
		{FormatTSV, "level\tpage_num", false},
		{FormatPDF, "%PDF-1.5\n%%EOF\n", true},
		{FormatPDF, "%PDF-1.5\n1 0 obj", false},
	} {
		err := verifyOutput(tc.format, strings.NewReader(tc.data))
		if (err == nil) != tc.ok {
			t.Fatalf("verifyOutput(%s, %q) = %v", tc.format, tc.data, err)
		}
	}
}
