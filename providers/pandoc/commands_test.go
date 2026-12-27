package pandoc

import (
	"archive/zip"
	"bytes"
	"hash/crc32"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"-note", "real/-note"} {
		if err := os.WriteFile(name, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct{ op, arg, first, text string }{
		{"inputs", "", "--list-input-formats", "markdown"},
		{"outputs", "", "--list-output-formats", "html"},
		{"extensions", "markdown", "--list-extensions=markdown", "+smart"},
		{"styles", "", "--list-highlight-styles", "pygments"},
		{"languages", "", "--list-highlight-languages", "go"},
		{"template", "html", "--print-default-template=html", "$body$"},
		{"data", "abbreviations", "--print-default-data-file=abbreviations", "Dr."},
		{"style", "pygments", "--print-highlight-style=pygments", `{"text-styles":{"Alert":{}}}`},
		{"arguments", "note", "--dump-args", "-\nnote"},
		{"lua", "2+3", "lua", "5"},
		{"convert", "-note", "--sandbox", "<p>-note</p>"},
		{"convert", "link/../-note", "--sandbox", "<p>real/-note</p>"},
		{"media", "-note", "--sandbox", `[{"name":"-note","mime":"image/png","hex":"00"}]`},
		{"media", "link/../-note", "--sandbox", `[{"name":"real/-note","mime":"image/png","hex":"00"}]`},
	} {
		t.Run(tt.op+"/"+tt.arg, func(t *testing.T) {
			script := `[ "$1" = '` + tt.first + `' ] || exit 42
`
			if tt.op == "convert" || tt.op == "media" {
				want := "-note"
				if tt.arg == "link/../-note" {
					want = "real/-note"
				}
				script += `read -r name < "${PANDOC_DOCUMENT:-$5}" || :
[ "$name" = '` + want + `' ] || exit 42
`
			}
			if tt.op == "media" {
				var buf bytes.Buffer
				z := zip.NewWriter(&buf)
				if _, err := z.Create("doc"); err != nil {
					t.Fatal(err)
				}
				if err := z.SetComment("\n" + tt.arg + "\n"); err != nil {
					t.Fatal(err)
				}
				if err := z.Close(); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(tt.arg, buf.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
				script = `[ "$1" = --sandbox ] || exit 42
while read -r line; do name=$line; done < "$5"
[ "$name" = '` + tt.arg + `' ] || exit 42
`
			}
			c, _ := setup(t, script+"printf '%s\\n' '"+tt.text+"'")
			c.Path = "pandoc " + tt.op
			if tt.arg != "" {
				c.Args = []string{tt.arg}
			}
			for _, json := range []bool{false, true} {
				var out bytes.Buffer
				c.JSON = json
				c.Stdout = &out
				got := Provider.Handlers[c.Path](t.Context(), c)
				data, _ := got.Data.(map[string]any)
				text := tt.text + "\n"
				size := len(text)
				if tt.op == "media" {
					size = 1
				}
				if data["text"] != text || data["bytes"] != size || data["crc32"] != int64(crc32.ChecksumIEEE([]byte(text))) || (json && out.Len() != 0) || (!json && out.String() != text) {
					t.Fatalf("%+v %q", got, out.String())
				}
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("-note", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ op, arg, script string }{
		{"convert", "missing/../-note", "exit 42"},
		{"media", "missing/../-note", "exit 42"},
		{"arguments", "a\nb", "exit 42"},
		{"lua", "1+", "echo 'invalid expression' >&2; exit 1"},
		{"media", "-note", "echo 'invalid DOCX' >&2; exit 1"},
		{"template", "invalid", "echo 'Could not find data file' >&2; exit 97"},
		{"style", "invalid", "echo 'Unknown highlight-style' >&2; exit 6"},
		{"extensions", "invalid", "echo 'is not a recognized reader or writer format' >&2; exit 6"},
		{"data", "invalid", "exit 42"},
		{"convert", "-note", "echo 'is not UTF-8 encoded: falling back to latin1.' >&2; echo wrong"},
		{"convert", "-note", "exit 23"},
		{"convert", "-note", "exit 44"},
		{"convert", "-note", "exit 63"},
		{"convert", "-note", "exit 64"},
		{"convert", "-note", "exit 93"},
	} {
		t.Run(tt.op, func(t *testing.T) {
			c, r := setup(t, tt.script)
			c.Path = "pandoc " + tt.op
			c.Args = []string{tt.arg}
			for _, json := range []bool{false, true} {
				c.JSON = json
				if v := r.Decide(Provider.Handlers[c.Path](t.Context(), c)); v != (contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}) {
					t.Fatal(v)
				}
			}
		})
	}
}
