package trafilatura

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/trafilatura/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestStructuredTextAndMetadata(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	cmd, ok := m.Command("trafilatura extract")
	if !ok {
		t.Fatal("missing trafilatura extract command")
	}
	_, dataSchema := cmd.Answer(false)
	validator, err := contract.Compile(dataSchema)
	if err != nil {
		t.Fatal(err)
	}

	teiBody := `<TEI xmlns="http://www.tei-c.org/ns/1.0"><teiHeader><fileDesc><titleStmt><title type="main">Winter garden</title><author>Test Writer</author></titleStmt><sourceDesc><biblFull><publicationStmt><date>2024-01-14</date></publicationStmt></biblFull></sourceDesc></fileDesc><profileDesc><creation><date type="download">2026-12-30</date></creation></profileDesc></teiHeader><text><body><div type="entry"><ab rend="h1">Winter garden</ab><p>Body line.</p></div></body></text></TEI>`
	jsonBody := `{"title":"Winter garden","author":"Test Writer","date":"2024-01-14","filedate":"2026-12-30","text":"Winter garden\nBody line.","comments":""}`
	jsonNoMeta := `{"text":"Winter garden\nBody line.","filedate":"2026-12-30","comments":""}`

	for _, tc := range []struct {
		name     string
		format   string
		body     string
		wantText string
		wantMeta *client.Metadata
	}{
		{"xmltei-meta", "xmltei", teiBody, "Winter garden\nBody line.", &client.Metadata{Title: "Winter garden", Author: "Test Writer", Date: "2024-01-14"}},
		{"json-meta", "json", jsonBody, "Winter garden\nBody line.", &client.Metadata{Title: "Winter garden", Author: "Test Writer", Date: "2024-01-14"}},
		{"json-no-meta", "json", jsonNoMeta, "Winter garden\nBody line.", nil},
		{"text-plain", "text", "Winter garden\nBody line.", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.format == "text" {
				fake(t, `/bin/cat >/dev/null
if [ "$1" = --json ]; then printf '%s\n' '{"text":"Winter garden\nBody line."}'; else printf '%s\n' 'Winter garden' 'Body line.'; fi`)
			} else {
				fake(t, `printf '%s\n' '`+tc.body+`'`)
			}
			for _, machine := range []bool{true, false} {
				var stdout bytes.Buffer
				out := extract(t.Context(), provider.Call{
					Path:    "trafilatura extract",
					Args:    []string{"-"},
					Flags:   map[string]string{"format": tc.format},
					JSON:    machine,
					Printer: testPrinter(t),
					Stdin:   strings.NewReader("<p>sample</p>"),
					Stdout:  &stdout,
				})
				if got := registry(t).Decide(out); got.Exit != 0 {
					t.Fatalf("machine=%v exit=%d out=%+v", machine, got.Exit, out)
				}
				data, ok := out.Data.(map[string]any)
				if !ok {
					t.Fatalf("machine=%v unexpected data type %T", machine, out.Data)
				}
				raw, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				if err := validator.Validate(raw); err != nil {
					t.Fatalf("machine=%v schema validation failed: %v (raw=%s)", machine, err, raw)
				}
				if tc.wantText == "" {
					if _, exists := data["text"]; exists {
						t.Fatalf("machine=%v unexpected text field: %+v", machine, data["text"])
					}
				} else if data["text"] != tc.wantText {
					t.Fatalf("machine=%v text=%q want %q", machine, data["text"], tc.wantText)
				}
				if tc.wantMeta == nil {
					if _, exists := data["metadata"]; exists {
						t.Fatalf("machine=%v unexpected metadata field: %+v", machine, data["metadata"])
					}
				} else if !reflect.DeepEqual(data["metadata"], tc.wantMeta) {
					t.Fatalf("machine=%v metadata=%+v want %+v", machine, data["metadata"], tc.wantMeta)
				}
				if machine && stdout.Len() != 0 {
					t.Fatalf("JSON mode wrote stdout: %q", stdout.String())
				}
				if !machine && stdout.String() != tc.body+"\n" {
					t.Fatalf("human stdout=%q want %q", stdout.String(), tc.body+"\n")
				}
			}
		})
	}
}
