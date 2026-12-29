package provider

import (
	"bytes"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestDisplayPath(t *testing.T) {
	prefix := strings.Repeat("é", 40)
	suffix := strings.Repeat("a", 32) + "/one.txt"
	if got := DisplayPath(prefix + "hidden" + suffix); got != `"`+prefix+"…"+suffix+`"` {
		t.Fatal(got)
	}
	if got := DisplayPath("a\nb"); got != `"a\nb"` {
		t.Fatal(got)
	}
}

func TestPendingWriteWith(t *testing.T) {
	extra := PendingCheck{ID: "input.decode", Message: "Decode the input"}
	for _, overwrite := range []bool{false, true} {
		got := PendingWriteWith(nil, overwrite, extra)
		if len(got) != 2 || got[0] != PendingWrite(nil, overwrite)[0] || got[1] != extra {
			t.Fatal(got)
		}
	}
}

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
}
