package kepubify

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/kepubify/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	in := func(name string) string { return dir + "/" + name }
	input := book(t, in("a.epub"))
	writeFile(t, in("old.kepub.epub"), "old")
	if err := os.Symlink(input, in("alias.kepub.epub")); err != nil {
		t.Fatal(err)
	}
	closed := book(t, filepath.Join(t.TempDir(), "closed.epub"))
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"folder.kepub": 0o700, "closed": 0o500} {
		if err := os.Mkdir(in(name), mode); err != nil {
			t.Fatal(err)
		}
	}
	usage, force, x := contract.UsageInvalid, flags{"force": "true"}, in("x.kepub.epub")
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		lists         lists
		code          contract.Code
	}{
		"missing input":     {in("none.epub"), x, nil, nil, usage},
		"folder input":      {dir, x, nil, nil, usage},
		"plain epub name":   {input, in("x.epub"), nil, nil, usage},
		"no name":           {input, in("x"), nil, nil, usage},
		"no folder":         {input, in("none/x.kepub.epub"), nil, nil, usage},
		"input as output":   {input, input, force, nil, usage},
		"link to input":     {input, in("alias.kepub.epub"), force, nil, usage},
		"hyphenation":       {input, x, flags{"hyphenation": "auto"}, nil, usage},
		"empty css":         {input, x, nil, lists{"css": {" "}}, usage},
		"css ends style":    {input, x, nil, lists{"css": {"p{}</STYLE ><b>"}}, usage},
		"css ends CDATA":    {input, x, nil, lists{"css": {`p{content:"]]>"}`}}, usage},
		"css and replace":   {input, x, nil, lists{"css": {`p{content:"]]>"}`}, "replace": {"river|<b>"}}, usage},
		"folder output":     {input, in("folder.kepub"), force, nil, usage},
		"closed input":      {closed, x, nil, nil, usage},
		"closed folder":     {input, in("closed/x.kepub"), nil, nil, usage},
		"css control":       {input, x, nil, lists{"css": {"p{}\x01"}}, usage},
		"replace no bar":    {input, x, nil, lists{"replace": {"river"}}, usage},
		"replace nothing":   {input, x, nil, lists{"replace": {"|river"}}, usage},
		"replace not UTF-8": {input, x, nil, lists{"replace": {"river|\xff"}}, usage},
		"occupied":          {input, in("old.kepub.epub"), nil, nil, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.flags, tc.lists, tc.input, tc.output), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func encrypted(method string) edits {
	return edits{"META-INF/encryption.xml": `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><EncryptedData xmlns="http://www.w3.org/2001/04/xmlenc#"><EncryptionMethod Algorithm="` + method + `"/></EncryptedData></encryption>`}
}

func TestBadBooks(t *testing.T) {
	tool(t, "")
	raw, err := os.ReadFile("testdata/book.epub")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := read(t, "testdata/book.epub")
	opf := files["OEBPS/content.opf"]
	damage := func(mark string, skip int) string {
		copied := bytes.Clone(raw)
		copied[bytes.Index(copied, []byte(mark))+len(mark)+skip] ^= 0xff
		return string(copied)
	}
	invalid := client.CodeInputInvalid
	for name, tc := range map[string]struct {
		data    string
		changes edits
		code    contract.Code
	}{
		"empty":             {"", nil, invalid},
		"no zip":            {"hello", nil, invalid},
		"cut":               {string(raw[:len(raw)/2]), nil, invalid},
		"cut index":         {string(raw[:len(raw)-60]), nil, invalid},
		"damaged chapter":   {damage("OEBPS/one.xhtml", 20), nil, invalid},
		"damaged picture":   {damage("OEBPS/pic.png", 5), nil, invalid},
		"no container":      {"", edits{"META-INF/container.xml": gone}, invalid},
		"cut container":     {"", edits{"META-INF/container.xml": files["META-INF/container.xml"][:90]}, invalid},
		"no package":        {"", edits{"OEBPS/content.opf": gone}, invalid},
		"cut package":       {"", edits{"OEBPS/content.opf": opf[:len(opf)-20]}, invalid},
		"no chapter":        {"", edits{"OEBPS/one.xhtml": gone, "OEBPS/two.xhtml": gone, "OEBPS/nav.xhtml": gone}, invalid},
		"cut encryption":    {"", edits{"META-INF/encryption.xml": "<encryption>"}, invalid},
		"encrypted chapter": {"", encrypted("http://www.w3.org/2001/04/xmlenc#aes128-cbc"), client.CodeInputEncrypted},
		"unknown method":    {"", encrypted(""), client.CodeInputEncrypted},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "a.epub")
			if tc.changes == nil {
				writeFile(t, input, tc.data)
			} else {
				edited(t, "testdata/book.epub", input, tc.changes)
			}
			providertest.Refuses(t, Provider, newCall(t, nil, nil, input, filepath.Join(dir, "x.kepub.epub")), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

// TestHiddenFonts accepts the two methods that hide a font, which are no DRM.
func TestHiddenFonts(t *testing.T) {
	for _, method := range []string{"http://www.idpf.org/2008/embedding", "http://ns.adobe.com/pdf/enc#RC"} {
		dir, made := t.TempDir(), t.TempDir()
		input := edited(t, "testdata/book.epub", filepath.Join(dir, "a.epub"), encrypted(method))
		edited(t, "testdata/plain.real", filepath.Join(made, "made.real"), encrypted(method))
		tool(t, `DATA='`+made+`'; name=made`)
		if v, data := run(t, newCall(t, nil, nil, input, filepath.Join(dir, "x.kepub.epub"))); v.Exit != 0 || data["documents"] != 3 {
			t.Errorf("%s: %+v", method, v)
		}
	}
}

func TestToolRefusals(t *testing.T) {
	usage := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	files, _ := read(t, "testdata/plain.real")
	for name, tc := range map[string]struct {
		script  string
		changes edits
		flags   flags
		lists   lists
		want    contract.Verdict
	}{
		"already a KEPUB":     {`counts='0 converted, 1 copied'`, nil, nil, nil, usage(client.CodeInputKepub)},
		"bad package":         {`echo '          Error (1): read source EPUB: parse OCF container: invalid OCF version "2.0"' >&2; exit 1`, nil, nil, nil, usage(client.CodeInputInvalid)},
		"broken markup":       {`case $name in replace) name=broken;; esac`, nil, nil, lists{"replace": {"river|<b>"}}, usage(contract.UsageInvalid)},
		"other failure":       {`echo '          Error (1): write: no space left' >&2; exit 1`, nil, nil, nil, failed},
		"other counts":        {`counts='0 converted, 0 copied'`, nil, nil, nil, failed},
		"no file":             {`echo '1 total: 1 converted, 0 copied, 0 skipped, 0 errored'; exit 0`, nil, nil, nil, failed},
		"cut":                 {`/usr/bin/head -c 900 "$DATA/plain.real" > "$out.cut"; DATA="${out%/*}"; /bin/mv "$out.cut" "$DATA/cut.real"; name=cut`, nil, nil, nil, failed},
		"no css":              {`name=plain`, nil, nil, lists{"css": {"p{}"}}, failed},
		"other hyphenation":   {`name=off`, nil, flags{"hyphenation": "on"}, nil, failed},
		"other replacement":   {`name=plain`, nil, nil, lists{"replace": {"river|brook"}}, failed},
		"lost chapter":        {"", edits{"OEBPS/two.xhtml": gone}, nil, nil, failed},
		"lost picture":        {"", edits{"OEBPS/pic.png": gone}, nil, nil, failed},
		"changed picture":     {"", edits{"OEBPS/pic.png": "other"}, nil, nil, failed},
		"unconverted chapter": {"", edits{"OEBPS/two.xhtml": "<html/>"}, nil, nil, failed},
		"extra file":          {"", edits{"OEBPS/more.xhtml": "x"}, nil, nil, failed},
		"kept rubbish":        {"", edits{".DS_Store": "x"}, nil, nil, failed},
		"wrong type":          {"", edits{"mimetype": "application/zip"}, nil, nil, failed},
		"cut package":         {"", edits{"OEBPS/content.opf": files["OEBPS/content.opf"][:200]}, nil, nil, failed},
	} {
		t.Run(name, func(t *testing.T) {
			script := tc.script
			if tc.changes != nil {
				made := t.TempDir()
				edited(t, "testdata/plain.real", filepath.Join(made, "made.real"), tc.changes)
				script = `DATA='` + made + `'; name=made`
			}
			tool(t, script)
			dir := t.TempDir()
			f := flags{"force": "true"}
			for name, value := range tc.flags {
				f[name] = value
			}
			input, old := book(t, filepath.Join(dir, "a.epub")), writeFile(t, filepath.Join(dir, "x.kepub.epub"), "old")
			providertest.Refuses(t, Provider, newCall(t, f, tc.lists, input, old), tc.want, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := book(t, filepath.Join(dir, "a.epub"))
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, newCall(t, nil, nil, input, filepath.Join(dir, "x.kepub.epub")), want, dir)
}
