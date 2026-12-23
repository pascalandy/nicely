package tesseract

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/tesseract/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestOwnCodesAndLocalizedOutput(t *testing.T) {
	printer := testPrinter(t)
	reg := registry(t)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.png")
	writeFile(t, sample, "image bytes")
	dest := filepath.Join(dir, "out.txt")
	ocr := func(format client.Format, args []string, flags map[string]string) contract.Outcome {
		return handleOCR(format)(t.Context(), provider.Call{
			Path: "tesseract text", Args: args, Flags: flags, JSON: true, Printer: printer,
		})
	}

	t.Run("invalid image", func(t *testing.T) {
		installFakeTesseract(t, `echo "Image file not an image cannot be read!" >&2; exit 1`)
		out := ocr(client.FormatText, []string{sample, dest}, nil)
		if v := reg.Decide(out); v.Lead != client.CodeInvalidImage || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("language unavailable although tesseract exits zero", func(t *testing.T) {
		installFakeTesseract(t, `echo "HELLO"; echo "Failed loading language 'nope'" >&2; exit 0`)
		out := ocr(client.FormatText, []string{sample, dest}, map[string]string{"ocr-lang": "eng+nope"})
		if v := reg.Decide(out); v.Lead != client.CodeLanguageUnavailable || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
		if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("partial result was published: %v", err)
		}
	})

	t.Run("blank image gives empty output", func(t *testing.T) {
		installFakeTesseract(t, `exit 0`)
		out := ocr(client.FormatText, []string{sample, filepath.Join(dir, "blank.txt")}, nil)
		if v := reg.Decide(out); v.Lead != client.CodeEmptyOutput || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("truncated hOCR is a failure, not a publication", func(t *testing.T) {
		installFakeTesseract(t, `echo '<?xml version="1.0"?>'; exit 0`)
		hocr := filepath.Join(dir, "partial.hocr")
		out := ocr(client.FormatHOCR, []string{sample, hocr}, nil)
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
		if _, err := os.Lstat(hocr); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("truncated output was published: %v", err)
		}
	})

	t.Run("unmatched failure maps to runtime", func(t *testing.T) {
		installFakeTesseract(t, `echo "boom" >&2; exit 1`)
		out := ocr(client.FormatText, []string{sample, dest}, nil)
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("output conflict maps to TESSERACT_OUTPUT_CONFLICT", func(t *testing.T) {
		out := mapError(provider.Call{Printer: printer}, &client.OutputConflictError{Path: dest})
		if v := reg.Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("unreadable input maps to TESSERACT_PERMISSION_DENIED", func(t *testing.T) {
		installFakeTesseract(t, `exit 0`)
		locked := filepath.Join(dir, "locked.png")
		writeFile(t, locked, "image bytes")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		out := ocr(client.FormatText, []string{locked, filepath.Join(dir, "locked.txt")}, nil)
		if v := reg.Decide(out); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("localized dry-run stdout", func(t *testing.T) {
		installFakeTesseract(t, `exit 0`)
		var stdout bytes.Buffer
		out := handleOCR(client.FormatText)(t.Context(), provider.Call{
			Path: "tesseract text", Args: []string{sample, dest},
			Flags: map[string]string{"dry-run": "true"}, Stdout: &stdout, Printer: printer,
		})
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Planned OCR") {
			t.Fatalf("unexpected dry run: %+v stdout=%q", out, stdout.String())
		}
		if data := dataOf(t, out); data["dry_run"] != true {
			t.Fatalf("dry run did not report dry_run: %+v", data)
		}
	})

	t.Run("languages parse", func(t *testing.T) {
		installFakeTesseract(t, `if [ "$1" = "--list-langs" ]; then printf 'List of available languages in "/usr/share/tessdata/" (2):\neng\nosd\n'; exit 0; fi; exit 1`)
		out := handleLanguages(t.Context(), provider.Call{Path: "tesseract languages", JSON: true, Printer: printer})
		if len(out.Errors) != 0 || dataOf(t, out)["count"] != 2 {
			t.Fatalf("got %+v", out)
		}
	})

	t.Run("languages drift maps to runtime", func(t *testing.T) {
		installFakeTesseract(t, `if [ "$1" = "--list-langs" ]; then echo "unexpected header"; exit 0; fi; exit 1`)
		out := handleLanguages(t.Context(), provider.Call{Path: "tesseract languages", JSON: true, Printer: printer})
		if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("parameters count rows", func(t *testing.T) {
		installFakeTesseract(t, `if [ "$1" = "--print-parameters" ]; then printf 'Tesseract parameters:\nname\t1\tdesc\nother\t0\tdesc\n'; exit 0; fi; exit 1`)
		out := handleParameters(t.Context(), provider.Call{Path: "tesseract parameters", JSON: true, Printer: printer})
		if len(out.Errors) != 0 || dataOf(t, out)["count"] != 2 {
			t.Fatalf("got %+v", out)
		}
	})
}
