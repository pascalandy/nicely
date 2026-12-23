package editly

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/editly/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestConfirmInEachLanguage(t *testing.T) {
	own, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range providertest.ConfirmCases(t, own) {
		t.Run(tc.Name, func(t *testing.T) {
			var wantCode contract.Code
			wantKey := ""
			if !tc.Accepted {
				wantCode, wantKey = contract.ConfirmationRequired, "editly.confirm.declined"
			}
			var out bytes.Buffer
			r := &request{
				call: provider.Call{
					Mode:    contract.Interactive,
					Printer: tc.Printer,
					Stdin:   strings.NewReader(tc.Input),
					Stdout:  &out,
				},
				target: client.OutputTarget{Raw: "/tmp/out.mp4"},
			}
			code, key := r.confirm(t.Context())
			if code != wantCode || key != wantKey {
				t.Fatalf("confirm(%q) = (%q, %q), want (%q, %q)", tc.Input, code, key, wantCode, wantKey)
			}
			if !strings.Contains(out.String(), tc.Choices) {
				t.Fatalf("prompt %q does not show %s", out.String(), tc.Choices)
			}
		})
	}
}
