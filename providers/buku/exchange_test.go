package buku

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestExchangeRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		path  string
		args  []string
		opts  flags
		extra string
		env   flags
		code  contract.Code
	}{
		"cut list":            {"import", []string{"$D/cut.html"}, nil, "", flags{"CONTENTS": "[" + two + "]", "AFTER": "[" + one + "," + two + "]"}, client.CodeInputInvalid},
		"folder as output":    {"export", []string{"$D/folder.md"}, flags{"force": "true"}, "", flags{"CONTENTS": "[" + one + "]"}, usage},
		"no input":            {"import", []string{"$D/none.html"}, nil, "", nil, client.CodeFileNotFound},
		"folder as input":     {"import", []string{"$D"}, flags{"format": "html"}, "", nil, usage},
		"unknown input":       {"import", []string{"$D/locked.db.enc"}, nil, "", nil, usage},
		"database as input":   {"import", []string{"$D/b.db"}, nil, "", nil, usage},
		"nothing to import":   {"import", []string{"$D/in.html"}, nil, "", nil, client.CodeNoBookmarks},
		"cut input":           {"import", []string{"$D/in.html"}, nil, says("ff_json: JSON Decode Error", "0"), nil, client.CodeInputInvalid},
		"input that crashes":  {"import", []string{"$D/in.html"}, nil, `[ "$1" = -p ] || exit 1`, nil, client.CodeInputInvalid},
		"import lost one":     {"import", []string{"$D/in.html"}, nil, "", flags{"CONTENTS": "[" + two + "]", "AFTER": "[" + one + "]"}, contract.Runtime},
		"occupied output":     {"export", []string{"$D/kept.md"}, nil, "", nil, contract.ConfirmationRequired},
		"export to JSON":      {"export", []string{"$D/out.json"}, nil, "", nil, usage},
		"unknown output":      {"export", []string{"$D/out"}, nil, "", nil, usage},
		"output in no folder": {"export", []string{"$D/none/out.md"}, nil, "", nil, usage},
		"over the database":   {"export", []string{"$D/b.db"}, flags{"force": "true"}, "", nil, usage},
		"nothing to export":   {"export", []string{"$D/out.md"}, flags{"database": "$D/empty.db"}, "", nil, client.CodeNoBookmarks},
		"cut export":          {"export", []string{"$D/out.xbel"}, nil, "", flags{"EXPORT": `<bookmark href="https://example.com/a">`}, contract.Runtime},
		"short export":        {"export", []string{"$D/kept.md"}, flags{"force": "true"}, "", flags{"EXPORT": "# nothing"}, contract.Runtime},
		"changed copy":        {"export", []string{"$D/out.db"}, nil, "", flags{"CONTENTS": "[" + two + "]"}, contract.Runtime},
		"broken RSS":          {"export", []string{"$D/out.rss"}, nil, `case "$1" in --import=*) exit 1;; esac`, flags{"EXPORT": `<link href=></feed>`}, client.CodeFormatUnfit},
	} {
		t.Run(name, func(t *testing.T) {
			fakeTool(t, tc.extra, tc.env)
			dir := folder(t)
			put(t, dir, "cut.html", `<DL><p><DT><A HREF="https://example.com/b">B</A>`)
			if err := errors.Join(os.Symlink("nothing.db", dir+"/lost.db"), os.Mkdir(dir+"/folder.md", 0o700)); err != nil {
				t.Fatal(err)
			}
			refuses(t, request(t, dir, tc.path, tc.args, tc.opts), tc.code, dir)
		})
	}
}
