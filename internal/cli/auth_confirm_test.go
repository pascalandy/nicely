package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
)

func TestAuthConfirmNonEnglishCatalog(t *testing.T) {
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
	cats, err := i18n.Load(i18n.Locales(), coreLocalesFS(t), overlay)
	if err != nil {
		t.Fatal(err)
	}
	p := cats.Printer("fr-CA")
	confirm := confirmation{
		question: "Replace key?",
		required: "Required.",
		declined: "Declined.",
		hint:     "ncly auth login openai --force",
	}

	for _, tc := range []struct {
		name     string
		input    string
		wantDecl bool
	}{
		{name: "local short", input: "o\n"},
		{name: "local word upper", input: "OUI\n"},
		{name: "english y", input: "y\n"},
		{name: "english yes", input: "yes\n"},
		{name: "other word refused", input: "non\n", wantDecl: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := confirm.askReader(t.Context(), strings.NewReader(tc.input), p, command.Globals{NoColor: true}, true, &out)
			if !strings.Contains(out.String(), "[o/N]") {
				t.Fatalf("prompt %q does not show [o/N]", out.String())
			}
			if !tc.wantDecl {
				if err != nil {
					t.Fatalf("askReader(%q) returned error: %v", tc.input, err)
				}
				return
			}
			var failed *command.Failure
			if !errors.As(err, &failed) || len(failed.Outcome.Errors) != 1 || failed.Outcome.Errors[0].Code != contract.ConfirmationRequired || failed.Outcome.Errors[0].Message != "Declined." {
				t.Fatalf("askReader(%q) = %v, want CONFIRMATION_REQUIRED declined", tc.input, err)
			}
		})
	}
}

func coreLocalesFS(t *testing.T) fstest.MapFS {
	t.Helper()
	sub, err := locales.ReadFile("locales/en.toml")
	if err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{"en.toml": {Data: sub}}
}
