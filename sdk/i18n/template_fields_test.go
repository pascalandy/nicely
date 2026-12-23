package i18n

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

// TestCheckCatalogsRequiresTheOneFormOfANumber rejects an en.toml entry whose
// other form reads .Count or .N without a one form, and accepts it once one is
// present.
func TestCheckCatalogsRequiresTheOneFormOfANumber(t *testing.T) {
	entry := func(forms string) string { return "[\"item.count\"]\ndescription = \"d\"\n" + forms }
	cases := []struct{ name, without, with string }{
		{"Count", `other = "{{.Count}} items"`, `one = "{{.Count}} item"` + "\n" + `other = "{{.Count}} items"`},
		{"N", `other = "{{.N}} B"`, `one = "{{.N}} B"` + "\n" + `other = "{{.N}} B"`},
		{"Count with spaces", `other = "{{ .Count }} items"`, `one = "{{ .Count }} item"` + "\n" + `other = "{{ .Count }} items"`},
		{"empty one", `one = ""` + "\n" + `other = "{{.N}} B"`, `one = "{{.N}} B"` + "\n" + `other = "{{.N}} B"`},
		{"$.Count", `other = "{{$.Count}} items"`, `one = "{{$.Count}} item"` + "\n" + `other = "{{$.Count}} items"`},
		{"(.).Count", `other = "{{(.).Count}} items"`, `one = "{{(.).Count}} item"` + "\n" + `other = "{{(.).Count}} items"`},
		{"Count passed to a template", `other = '{{define "n"}}{{.}} items{{end}}{{template "n" .Count}}'`, `one = "{{.Count}} item"` + "\n" + `other = '{{define "n"}}{{.}} items{{end}}{{template "n" .Count}}'`},
		{"N in a template", `other = '{{define "n"}}{{.N}} B{{end}}{{template "n" .}}'`, `one = "{{.N}} B"` + "\n" + `other = '{{define "n"}}{{.N}} B{{end}}{{template "n" .}}'`},
		{"($).Count", `other = "{{($).Count}} items"`, `one = "{{.Count}} item"` + "\n" + `other = "{{($).Count}} items"`},
		{"((.)).Count", `other = "{{((.)).Count}} items"`, `one = "{{.Count}} item"` + "\n" + `other = "{{((.)).Count}} items"`},
		{"($).N", `other = "{{($).N}} B"`, `one = "{{.N}} B"` + "\n" + `other = "{{($).N}} B"`},
		{"a variable", `other = "{{$root := .}}{{$root.Count}} items"`, `one = "{{.Count}} item"` + "\n" + `other = "{{$root := .}}{{$root.Count}} items"`},
		{"Count behind another field", `other = "{{if .Show}}{{.Count}} items{{end}}"`, `one = "{{if .Show}}{{.Count}} item{{end}}"` + "\n" + `other = "{{if .Show}}{{.Count}} items{{end}}"`},
		{"N after a failing call", `other = "{{len .Items}} of {{.N}} B"`, `one = "{{len .Items}} of {{.N}} B"` + "\n" + `other = "{{len .Items}} of {{.N}} B"`},
	}
	for _, c := range cases {
		fsys := fstest.MapFS{"en.toml": {Data: []byte(entry(c.without + "\n"))}}
		err := CheckCatalogs(fsys, "")
		if err == nil || !strings.HasPrefix(err.Error(), "en.toml: item.count ") || !strings.Contains(err.Error(), "one form") {
			t.Errorf("%s: got %v, want error naming en.toml, item.count, and one form", c.name, err)
		}
		fsys["en.toml"] = &fstest.MapFile{Data: []byte(entry(c.with + "\n"))}
		if err := CheckCatalogs(fsys, ""); err != nil {
			t.Errorf("%s with one form: %v", c.name, err)
		}
	}
	for _, other := range []string{"No items.", "{{.Name}} is ready.", "{{.Number}} of {{.Counter}}", `{{define "other"}}Ready.{{end}}{{template "other" .}}`, "{{range .}}{{.}} is ready.{{end}}"} {
		fsys := fstest.MapFS{"en.toml": {Data: []byte(entry(fmt.Sprintf("other = %q\n", other)))}}
		if err := CheckCatalogs(fsys, ""); err != nil {
			t.Errorf("%q needs only other: %v", other, err)
		}
	}
}

func TestCheckCatalogsTemplateFields(t *testing.T) {
	en := "[\"flags\"]\ndescription = \"d\"\none = \"Give one of {{.Flags}}.\"\nother = \"Give {{.Count}} of {{.Flags}}.\"\n"
	// Unknown field in translation is refused.
	unknown := fstest.MapFS{
		"en.toml":    {Data: []byte(en)},
		"fr-CA.toml": {Data: []byte("[\"flags\"]\none = \"Donnez {{.Count}} de {{.Flags}} {{.Extra}}.\"\nother = \"Donnez {{.Count}} de {{.Flags}}.\"\n")},
	}
	if err := CheckCatalogs(unknown, ""); err == nil || !strings.Contains(err.Error(), "unknown template field .Extra") {
		t.Errorf("unknown field: got %v, want refusal", err)
	}
	// Field missing from the entire union (other-only language) is refused.
	missingUnion := fstest.MapFS{
		"en.toml": {Data: []byte(en)},
		"ja.toml": {Data: []byte("[\"flags\"]\nother = \"{{.Flags}} のうち1つを指定してください。\"\n")},
	}
	if err := CheckCatalogs(missingUnion, ""); err == nil || !strings.Contains(err.Error(), "lacks template field .Count") {
		t.Errorf("missing union field in ja: got %v, want refusal", err)
	}
	// Missing non-number field in one form is refused even for exact-1 languages.
	missingFlags := fstest.MapFS{
		"en.toml": {Data: []byte(en)},
		"es.toml": {Data: []byte("[\"flags\"]\none = \"Indique uno.\"\nother = \"Indique {{.Count}} de {{.Flags}}.\"\n")},
	}
	if err := CheckCatalogs(missingFlags, ""); err == nil || !strings.Contains(err.Error(), "lacks template field .Flags") {
		t.Errorf("missing Flags in one: got %v, want refusal", err)
	}
	// Missing number field (Count or N) in one is refused for fr-CA, pt-BR, and ru.
	for lang, body := range map[string]string{
		"fr-CA": "[\"flags\"]\none = \"Donnez un de {{.Flags}}.\"\nother = \"Donnez {{.Count}} de {{.Flags}}.\"\n",
		"pt-BR": "[\"flags\"]\none = \"Informe um de {{.Flags}}.\"\nother = \"Informe {{.Count}} de {{.Flags}}.\"\n",
		"ru":    "[\"flags\"]\none = \"Укажите один из {{.Flags}}.\"\nfew = \"Укажите {{.Count}} из {{.Flags}}.\"\nmany = \"Укажите {{.Count}} из {{.Flags}}.\"\nother = \"Укажите {{.Count}} из {{.Flags}}.\"\n",
	} {
		fsys := fstest.MapFS{"en.toml": {Data: []byte(en)}, lang + ".toml": {Data: []byte(body)}}
		if err := CheckCatalogs(fsys, ""); err == nil || !strings.Contains(err.Error(), "(one) lacks template field .Count") {
			t.Errorf("%s omitting Count in one: got %v, want refusal", lang, err)
		}
	}
	enUnit := "[\"size\"]\ndescription = \"d\"\none = \"{{.N}} byte\"\nother = \"{{.N}} bytes\"\n"
	frMissingN := fstest.MapFS{
		"en.toml":    {Data: []byte(enUnit)},
		"fr-CA.toml": {Data: []byte("[\"size\"]\none = \"un octet\"\nother = \"{{.N}} octets\"\n")},
	}
	if err := CheckCatalogs(frMissingN, ""); err == nil || !strings.Contains(err.Error(), "(one) lacks template field .N") {
		t.Errorf("fr-CA omitting N in one: got %v, want refusal", err)
	}
	// Missing number field in one is allowed for es, de, it, tr; and in zero for ar.
	for lang, body := range map[string]string{
		"es": "[\"flags\"]\none = \"Indique uno de {{.Flags}}.\"\nother = \"Indique {{.Count}} de {{.Flags}}.\"\n",
		"de": "[\"flags\"]\none = \"Geben Sie eine von {{.Flags}} an.\"\nother = \"Geben Sie {{.Count}} von {{.Flags}} an.\"\n",
		"it": "[\"flags\"]\none = \"Indica uno tra {{.Flags}}.\"\nother = \"Indica {{.Count}} tra {{.Flags}}.\"\n",
		"tr": "[\"flags\"]\none = \"{{.Flags}} arasından birini verin.\"\nother = \"{{.Flags}} arasından {{.Count}} tane verin.\"\n",
		"ar": "[\"flags\"]\nzero = \"لا توجد خيارات في {{.Flags}}.\"\none = \"أعط خيارا واحدا من {{.Flags}}.\"\ntwo = \"أعط {{.Count}} من {{.Flags}}.\"\nfew = \"أعط {{.Count}} من {{.Flags}}.\"\nmany = \"أعط {{.Count}} من {{.Flags}}.\"\nother = \"أعط {{.Count}} من {{.Flags}}.\"\n",
	} {
		fsys := fstest.MapFS{"en.toml": {Data: []byte(en)}, lang + ".toml": {Data: []byte(body)}}
		if err := CheckCatalogs(fsys, ""); err != nil {
			t.Errorf("%s omitting Count in exact-1 or zero form: got %v, want nil", lang, err)
		}
	}
}
