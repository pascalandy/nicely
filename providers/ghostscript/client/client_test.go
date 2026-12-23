package client

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

// TestMapOutputPatterns checks each diagnostic that sources/gs-experiments.txt records. Each case
// names the typed error it must give, and the unmatched Error: lines give RUNTIME.
func TestMapOutputPatterns(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stdout string
		stderr string
		want   error
	}{
		{"clean run", "", "", nil},
		{"past the last page (E7)", "\nRequested FirstPage is greater than the number of pages in the file: 2\n   No pages will be processed.\n", "", &PageOutOfRangeError{}},
		{"damaged file with page arguments reports zero pages too", "   **** Error: Couldn't initialise file.\n               Output may be incorrect.\n\nRequested FirstPage is greater than the number of pages in the file: 0\n   No pages will be processed (FirstPage > LastPage).\n", "", &InputInvalidError{}},
		{"corrupt cross-reference (E6)", "   **** Error: Couldn't initialise file.\n               Output may be incorrect.\n", "", &InputInvalidError{}},
		{"non-PDF content named .pdf (E4)", "Error: /stackunderflow in --not--\n", "", &InputInvalidError{}},
		{"PostScript syntax error", "Error: /syntaxerror in --token--\n", "", &InputInvalidError{}},
		{"PostScript file access (E17)", "Error: /invalidfileaccess in --file--\n", "", &InputInvalidError{}},
		{"missing input (E3)", "Error: /undefinedfilename in (nope.pdf)\n", "", &FileNotFoundError{}},
		{"unwritable output (E8)", "   **** Error: Page drawing error occurred.\n", "GPL Ghostscript 10.08.0: **** Could not open the file '/x.png'.\n", &OutputUnwritableError{}},
		{"unmatched page drawing error", "   **** Error: Page drawing error occurred.\n", "", &RuntimeError{}},
		{"unrecoverable without a pattern (E9)", "Unrecoverable error: undefined in get\n", "", &RuntimeError{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := mapOutput("in.pdf", 5, []byte(tc.stdout), []byte(tc.stderr))
			if tc.want == nil {
				if err != nil {
					t.Fatalf("clean run gave %v", err)
				}
				return
			}
			if err == nil || fmt.Sprintf("%T", err) != fmt.Sprintf("%T", tc.want) {
				t.Fatalf("error = %T %v, want %T", err, err, tc.want)
			}
		})
	}
}

func TestMapOutputKeepsThePageNumber(t *testing.T) {
	err := mapOutput("in.pdf", 5, []byte("Requested FirstPage is greater than the number of pages in the file: 2\n"), nil)
	var pageErr *PageOutOfRangeError
	if !errors.As(err, &pageErr) || pageErr.Page != 5 || pageErr.Path != "in.pdf" {
		t.Fatalf("page error = %+v", err)
	}
}

func TestVerifyImageAcceptsCompleteFilesAndRefusesDamagedOnes(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if w, h, err := verifyImage(bytes.NewReader(pngBuf.Bytes()), FormatPNG); err != nil || w != 3 || h != 2 {
		t.Fatalf("complete PNG: %d x %d, %v", w, h, err)
	}
	if _, _, err := verifyImage(bytes.NewReader(pngBuf.Bytes()[:pngBuf.Len()-4]), FormatPNG); err == nil {
		t.Fatal("truncated PNG passed")
	}
	if _, _, err := verifyImage(bytes.NewReader(append(pngBuf.Bytes()[:pngBuf.Len()-12:pngBuf.Len()-12], []byte("junk")...)), FormatPNG); err == nil {
		t.Fatal("PNG without IEND passed")
	}

	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, img, nil); err != nil {
		t.Fatal(err)
	}
	if w, h, err := verifyImage(bytes.NewReader(jpegBuf.Bytes()), FormatJPEG); err != nil || w != 3 || h != 2 {
		t.Fatalf("complete JPEG: %d x %d, %v", w, h, err)
	}
	if _, _, err := verifyImage(bytes.NewReader(jpegBuf.Bytes()[:jpegBuf.Len()-2]), FormatJPEG); err == nil {
		t.Fatal("JPEG without its end marker passed")
	}
}

func TestGSFileArgAndEnvHygiene(t *testing.T) {
	for in, want := range map[string]string{
		"@sample.pdf": "./@sample.pdf",
		"-dash.pdf":   "./-dash.pdf",
		"sample.pdf":  "sample.pdf",
		"/abs/@a.pdf": "/abs/@a.pdf",
	} {
		if got := gsFileArg(in); got != want {
			t.Fatalf("gsFileArg(%q) = %q, want %q", in, got, want)
		}
	}
	prog := (Client{}).program("in.pdf", nil)
	for _, k := range []string{"GS_OPTIONS", "GS_DEVICE", "GS_LIB", "GS_FONTPATH"} {
		if v, ok := prog.Env[k]; !ok || v != "" {
			t.Fatalf("Program.Env[%q] = %q (ok=%v), want empty deletion", k, v, ok)
		}
	}
}

func TestCheckDocumentHead(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name    string
		content string
		wantErr bool
	}{
		{"PostScript", "%!PS-Adobe-3.0\n", false},
		{"PDF", "%PDF-1.7\n%%EOF\n", false},
		{"PDF after a prefix", "junk%PDF-1.4\n", false},
		{"plain text named as a document", "not a document\n", true},
		{"empty file", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "-"))
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkDocumentHead(path)
			var invalid *InputInvalidError
			if tc.wantErr && !errors.As(err, &invalid) {
				t.Fatalf("error = %v, want InputInvalidError", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestMapPublishErrorConflictAndExist(t *testing.T) {
	var conflict *OutputConflictError
	if err := mapPublishError("out.png", fmt.Errorf("replace: %w", platform.ErrOutputChanged)); !errors.As(err, &conflict) {
		t.Fatalf("conflict error = %v", err)
	}
	var overwrite *OverwriteRequiredError
	if err := mapPublishError("out.png", os.ErrExist); !errors.As(err, &overwrite) {
		t.Fatalf("exist error = %v", err)
	}
}

func TestCheckRenderRange(t *testing.T) {
	for _, tc := range []struct {
		page, resolution int
		wantKey          string
	}{
		{1, 150, ""},
		{1, 1200, ""},
		{0, 150, "page"},
		{1, 0, "resolution"},
		{1, 1201, "resolution"},
	} {
		err := checkRenderRange(tc.page, tc.resolution)
		var usage *UsageError
		switch {
		case tc.wantKey == "" && err != nil:
			t.Fatalf("page %d at %d dpi: %v", tc.page, tc.resolution, err)
		case tc.wantKey != "" && (!errors.As(err, &usage) || usage.HintKey != tc.wantKey):
			t.Fatalf("page %d at %d dpi: %v, want hint %s", tc.page, tc.resolution, err, tc.wantKey)
		}
	}
}

func TestCheckSettingsAcceptsOnlyDocumentedPresets(t *testing.T) {
	for _, preset := range []string{"default", "screen", "ebook", "printer", "prepress"} {
		if err := checkSettings(preset); err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
	}
	for _, bad := range []string{"", "minimal", "smallest", "/ebook"} {
		if err := checkSettings(bad); err == nil {
			t.Fatalf("%q passed", bad)
		}
	}
}

func TestRenderFormatDevices(t *testing.T) {
	if FormatPNG.device() != "png16m" || FormatJPEG.device() != "jpeg" {
		t.Fatalf("devices = %s, %s", FormatPNG.device(), FormatJPEG.device())
	}
}
