package subliminal

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

func TestConfirmNonEnglishCatalog(t *testing.T) {
	own, err := fs.Sub(Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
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
	cats, err := i18n.Load(i18n.Locales(), own, overlay)
	if err != nil {
		t.Fatal(err)
	}
	p := cats.Printer("fr-CA")

	for _, tc := range []struct {
		name     string
		input    string
		wantCode contract.Code
		wantKey  string
	}{
		{name: "local short", input: "o\n"},
		{name: "local word upper", input: "OUI\n"},
		{name: "english y", input: "y\n"},
		{name: "english yes", input: "yes\n"},
		{name: "other word refused", input: "non\n", wantCode: contract.ConfirmationRequired, wantKey: "subliminal.confirm.declined"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := &request{
				call: provider.Call{
					Mode:    contract.Interactive,
					Printer: p,
					Stdin:   strings.NewReader(tc.input),
					Stdout:  &out,
				},
			}
			code, key := r.confirm(t.Context(), "subliminal.confirm.overwrite", []tui.Fact{{Label: "Files", Value: "1"}})
			if code != tc.wantCode || key != tc.wantKey {
				t.Fatalf("confirm(%q) = (%q, %q), want (%q, %q)", tc.input, code, key, tc.wantCode, tc.wantKey)
			}
			if !strings.Contains(out.String(), "[o/N]") {
				t.Fatalf("prompt %q does not show [o/N]", out.String())
			}
		})
	}
}
