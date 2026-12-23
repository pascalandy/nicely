package provider

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
)

func TestPendingWriteAndDisplay(t *testing.T) {
	link := PendingWrite(nil, false)
	if len(link) != 1 || link[0].ID != "publication.link" || link[0].Message == "" {
		t.Fatalf("unexpected link pending check: %+v", link)
	}
	rename := PendingWrite(nil, true)
	if len(rename) != 1 || rename[0].ID != "publication.rename" || rename[0].Message == "" {
		t.Fatalf("unexpected rename pending check: %+v", rename)
	}
	if got := Display("a\nb"); got != `"a\nb"` {
		t.Fatalf("Display = %q, want quoted graphic", got)
	}
}

func TestPrintLineAndFail(t *testing.T) {
	var buf bytes.Buffer
	PrintLine(Call{Stdout: &buf}, "hello")
	PrintLine(Call{JSON: true, Stdout: &buf}, "ignored")
	if got := buf.String(); got != "hello\n" {
		t.Fatalf("PrintLine output = %q, want %q", got, "hello\n")
	}
	out := Fail(Call{}, contract.ConfirmationRequired, "confirm.declined", "confirm.hint", nil)
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired || out.Errors[0].Message == "" || out.Errors[0].Hint == "" {
		t.Fatalf("unexpected Fail outcome: %+v", out)
	}
}

func TestConfirmOverwrite(t *testing.T) {
	t.Run("non-interactive requires confirmation", func(t *testing.T) {
		ok, out := ConfirmOverwrite(t.Context(), Call{Mode: contract.NonInteractive}, "/tmp/out.bin")
		if ok || len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
			t.Fatalf("got ok=%v out=%+v", ok, out)
		}
	})

	t.Run("interactive yes confirms", func(t *testing.T) {
		var out bytes.Buffer
		ok, res := ConfirmOverwrite(t.Context(), Call{
			Mode: contract.Interactive, Stdin: strings.NewReader("y\n"), Stdout: &out,
		}, "/tmp/out.bin")
		if !ok || len(res.Errors) != 0 {
			t.Fatalf("got ok=%v res=%+v", ok, res)
		}
	})

	t.Run("interactive no declines", func(t *testing.T) {
		var out bytes.Buffer
		ok, res := ConfirmOverwrite(t.Context(), Call{
			Mode: contract.Interactive, Stdin: strings.NewReader("n\n"), Stdout: &out,
		}, "/tmp/out.bin")
		if ok || len(res.Errors) != 1 || res.Errors[0].Code != contract.ConfirmationRequired {
			t.Fatalf("got ok=%v res=%+v", ok, res)
		}
	})

	t.Run("non-English catalog accepts local and English answers", func(t *testing.T) {
		overlay := fstest.MapFS{
			"en.toml": {Data: []byte("")},
			"fr-CA.toml": {Data: []byte(`
["confirm.choices"]
description = "Test French confirmation choices."
other = "[o/N]"

["confirm.yes"]
description = "Test French confirmation answers."
other = "o, oui"
`)},
		}
		cats, err := i18n.Load(i18n.Locales(), overlay)
		if err != nil {
			t.Fatal(err)
		}
		p := cats.Printer("fr-CA")
		for _, tc := range []struct {
			name   string
			input  string
			wantOK bool
		}{
			{"local o", "o\n", true},
			{"local OUI", "OUI\n", true},
			{"english y", "y\n", true},
			{"english yes", "yes\n", true},
			{"refuse non", "non\n", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var out bytes.Buffer
				ok, res := ConfirmOverwrite(t.Context(), Call{
					Mode: contract.Interactive, Printer: p, Stdin: strings.NewReader(tc.input), Stdout: &out,
				}, "/tmp/out.bin")
				if ok != tc.wantOK {
					t.Fatalf("input %q: got ok=%v res=%+v, want ok=%v", tc.input, ok, res, tc.wantOK)
				}
				if !strings.Contains(out.String(), "[o/N]") {
					t.Fatalf("prompt %q does not show [o/N]", out.String())
				}
			})
		}
	})
}
