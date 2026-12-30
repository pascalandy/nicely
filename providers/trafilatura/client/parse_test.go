package client

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseDocumentTextAndMetadata(t *testing.T) {
	wantText := "Winter garden\nThe silver leaves shelter a small garden.\nEach morning we count the birds."
	wantMeta := &Metadata{Title: "Winter garden", Author: "Test Writer", Date: "2024-01-14"}

	csvWithMeta := strings.Join([]string{
		"null", "null", "6f20d2e235f4de2f", "null",
		"Winter garden", "null", "2024-01-14",
		`"` + wantText + `"`,
		"null", "null", "null", "Test Writer",
		"null", "null", "null", "null", "en", "2026-12-30",
	}, "\t") + "\r\n"

	csvNoMeta := strings.Join([]string{
		"null", "null", "7720d2e235f45e2e", "null",
		"null", "null", "null",
		`"` + wantText + `"`,
		"null", "null", "null", "null",
		"null", "null", "null", "null", "null", "2026-12-30",
	}, "\t") + "\r\n"

	xmlteiFull := `<TEI xmlns="http://www.tei-c.org/ns/1.0">
  <teiHeader>
    <fileDesc>
      <titleStmt>
        <title type="main">Winter garden</title>
        <author>Test Writer</author>
      </titleStmt>
      <sourceDesc>
        <biblFull>
          <publicationStmt>
            <date>2024-01-14</date>
          </publicationStmt>
        </biblFull>
      </sourceDesc>
    </fileDesc>
    <profileDesc>
      <creation>
        <date type="download">2026-12-30</date>
      </creation>
    </profileDesc>
  </teiHeader>
  <text>
    <body>
      <div type="entry">
        <ab rend="h1" type="header">Winter garden</ab>
        <p>The <hi rend="#b">silver</hi> leaves shelter a <ref target="https://example.com">small garden</ref>.</p>
        <p>Each morning we count the birds.</p>
      </div>
      <div type="comments"><p>Ignored comment</p></div>
    </body>
  </text>
</TEI>`

	xmlteiDownloadDateOnly := `<TEI xmlns="http://www.tei-c.org/ns/1.0">
  <teiHeader>
    <fileDesc>
      <titleStmt><title type="main"/></titleStmt>
      <sourceDesc><biblFull><publicationStmt><date/></publicationStmt></biblFull></sourceDesc>
    </fileDesc>
    <profileDesc>
      <creation><date type="download">2026-12-30</date></creation>
    </profileDesc>
  </teiHeader>
  <text><body><div type="entry"><p>Plain article.</p></div></body></text>
</TEI>`

	xmlFull := `<doc title="Winter garden" author="Test Writer" date="2024-01-14" filedate="2026-12-30">
  <main>
    <head rend="h1">Winter garden</head>
    <p>The <hi rend="#b">silver</hi> leaves shelter a <ref target="https://example.com">small garden</ref>.</p>
    <p>Each morning we count the birds.</p>
  </main>
  <comments><p>Ignored</p></comments>
</doc>`

	htmlFull := `<html>
  <head>
    <meta name="title" content="Winter garden"/>
    <meta name="author" content="Test Writer"/>
    <meta name="date" content="2024-01-14"/>
    <meta name="filedate" content="2026-12-30"/>
  </head>
  <body>
    <h1>Winter garden</h1>
    <p>The <strong>silver</strong> leaves shelter a <a href="https://example.com">small garden</a>.</p>
    <p>Each morning we count the birds.</p>
    <section class="comments"><p>Ignored</p></section>
  </body>
</html>`

	for _, tc := range []struct {
		name     string
		format   string
		input    string
		wantText string
		wantMeta *Metadata
	}{
		{
			name:     "json-with-metadata-ignores-filedate",
			format:   "json",
			input:    `{"title":"Winter garden","author":"Test Writer","date":"2024-01-14","filedate":"2026-12-30","text":"Winter garden\nThe silver leaves shelter a small garden.\nEach morning we count the birds.","comments":""}`,
			wantText: wantText,
			wantMeta: wantMeta,
		},
		{
			name:     "json-filedate-only-omits-metadata",
			format:   "json",
			input:    `{"title":null,"author":"","date":null,"filedate":"2026-12-30","text":"Plain article."}`,
			wantText: "Plain article.",
			wantMeta: nil,
		},
		{
			name:     "json-partial-metadata",
			format:   "json",
			input:    `{"title":"Only Title","author":null,"date":"","text":"Plain article."}`,
			wantText: "Plain article.",
			wantMeta: &Metadata{Title: "Only Title"},
		},
		{
			name:     "xmltei-with-metadata-excludes-download-date",
			format:   "xmltei",
			input:    xmlteiFull,
			wantText: wantText,
			wantMeta: wantMeta,
		},
		{
			name:     "xmltei-download-date-only-omits-metadata",
			format:   "xmltei",
			input:    xmlteiDownloadDateOnly,
			wantText: "Plain article.",
			wantMeta: nil,
		},
		{
			name:     "xml-with-metadata-ignores-filedate",
			format:   "xml",
			input:    xmlFull,
			wantText: wantText,
			wantMeta: wantMeta,
		},
		{
			name:     "xml-filedate-only-omits-metadata",
			format:   "xml",
			input:    `<doc filedate="2026-12-30"><main><p>Plain article.</p></main></doc>`,
			wantText: "Plain article.",
			wantMeta: nil,
		},
		{
			name:     "html-with-metadata-ignores-filedate",
			format:   "html",
			input:    htmlFull,
			wantText: wantText,
			wantMeta: wantMeta,
		},
		{
			name:     "html-filedate-only-omits-metadata",
			format:   "html",
			input:    `<html><head><meta name="filedate" content="2026-12-30"/></head><body><p>Plain article.</p></body></html>`,
			wantText: "Plain article.",
			wantMeta: nil,
		},
		{
			name:     "csv-with-metadata-ignores-filedate",
			format:   "csv",
			input:    csvWithMeta,
			wantText: wantText,
			wantMeta: wantMeta,
		},
		{
			name:     "csv-filedate-only-omits-metadata",
			format:   "csv",
			input:    csvNoMeta,
			wantText: wantText,
			wantMeta: nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseDocument(tc.format, tc.input)
			if !ok {
				t.Fatalf("parseDocument(%q) returned ok=false", tc.format)
			}
			if got.Text != tc.wantText {
				t.Fatalf("text = %q, want %q", got.Text, tc.wantText)
			}
			if !reflect.DeepEqual(got.Metadata, tc.wantMeta) {
				t.Fatalf("metadata = %+v, want %+v", got.Metadata, tc.wantMeta)
			}
		})
	}
}
