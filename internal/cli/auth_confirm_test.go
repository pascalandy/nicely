package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestAuthConfirmInEachLanguage(t *testing.T) {
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	confirm := confirmation{
		question: "Replace key?",
		required: "Required.",
		declined: "Declined.",
		hint:     "ncly auth login openai --force",
	}

	for _, tc := range providertest.ConfirmCases(t, own) {
		t.Run(tc.Name, func(t *testing.T) {
			var out bytes.Buffer
			err := confirm.askReader(t.Context(), strings.NewReader(tc.Input), tc.Printer, command.Globals{NoColor: true}, true, &out)
			if !strings.Contains(out.String(), tc.Choices) {
				t.Fatalf("prompt %q does not show %s", out.String(), tc.Choices)
			}
			if tc.Accepted {
				if err != nil {
					t.Fatalf("askReader(%q) returned error: %v", tc.Input, err)
				}
				return
			}
			var failed *command.Failure
			if !errors.As(err, &failed) || len(failed.Outcome.Errors) != 1 || failed.Outcome.Errors[0].Code != contract.ConfirmationRequired || failed.Outcome.Errors[0].Message != "Declined." {
				t.Fatalf("askReader(%q) = %v, want CONFIRMATION_REQUIRED declined", tc.Input, err)
			}
		})
	}
}
