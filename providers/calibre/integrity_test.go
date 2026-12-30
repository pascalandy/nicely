package calibre

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func check(t *testing.T, c provider.Call, code contract.Code, exit contract.ExitCode) contract.Outcome {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	if got := registry(t).Decide(out); got.Exit != exit || got.Lead != code {
		t.Fatalf("got %+v, want %s/%d: %+v", got, code, exit, out)
	}
	return out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestDuringRender(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir+"/input.epub", fixture(t, "book.epub"))
	pdf := writeFile(t, dir+"/valid.pdf", fixture(t, "book.pdf"))
	for _, kind := range []string{"create", "mode", "ctime"} {
		t.Run(kind, func(t *testing.T) {
			dst := dir + "/" + kind + ".pdf"
			c := newCall(t, "epub-to-pdf", nil, src, dst)
			c.Mode = contract.NonInteractive
			code, exit, want := contract.ConfirmationRequired, contract.ExitCode(2), "edited"
			action := "printf edited > '" + dst + "'"
			if kind != "create" {
				c.Flags["force"] = "true"
				writeFile(t, dst, "before")
				code, exit = "CALIBRE_OUTPUT_CONFLICT", 1
				if kind == "mode" {
					action = "/bin/chmod 644 '" + dst + "'"
					want = "before"
				} else {
					action = "/bin/touch -r '" + dst + "' '" + dir + "/stamp'; /bin/sleep .02; " + action + "; /bin/touch -r '" + dir + "/stamp' '" + dst + "'"
				}
			}
			tool(t, action+"; /bin/cp '"+pdf+"' \"$2\"")
			check(t, c, code, exit)
			got, err := os.ReadFile(dst)
			must(t, err)
			if string(got) != want {
				t.Fatal("concurrent content lost")
			}
			info, err := os.Stat(dst)
			must(t, err)
			if kind == "mode" && info.Mode().Perm() != 0o644 {
				t.Fatal(info.Mode())
			}
		})
	}
}

func TestPathsAndHumanOutput(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir+"/input.epub", fixture(t, "book.epub"))
	must(t, os.Chmod(src, 0o644))
	pdf := writeFile(t, dir+"/valid.pdf", fixture(t, "book.pdf"))
	tool(t, "/bin/cp '"+pdf+"' \"$2\"")
	must(t, os.MkdirAll(dir+"/real/sub", 0o700))
	must(t, os.Symlink(dir+"/real/sub", dir+"/link"))
	must(t, os.Symlink(pdf, dir+"/sym.pdf"))
	must(t, os.Link(src, dir+"/alias.pdf"))
	must(t, os.Mkdir(dir+"/folder.pdf", 0o700))
	must(t, syscall.Mkfifo(dir+"/fifo.epub", 0o600))
	for _, dry := range []string{"true", "false"} {
		c := newCall(t, "epub-to-pdf", flags{"dry-run": dry}, src, pdf)
		c.Mode = contract.NonInteractive
		check(t, c, contract.ConfirmationRequired, 2)
		c.Flags["force"] = "true"
		for _, name := range []string{"sym.pdf", "alias.pdf", "folder.pdf", "absent/../out.pdf"} {
			c.Args[1] = dir + "/" + name
			check(t, c, "CALIBRE_INPUT_INVALID", 2)
		}
		c.Args = []string{dir + "/fifo.epub", dir + "/out.pdf"}
		check(t, c, "CALIBRE_INPUT_INVALID", 2)
	}
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	dst := dir + "/real/out.pdf"
	c := newCall(t, "epub-to-pdf", nil, src, dir+"/link/../out.pdf")
	var buf bytes.Buffer
	c.JSON = false
	c.Stdout = &buf
	for _, step := range []struct {
		dry, text string
		perm      os.FileMode
	}{{"true", "Would write", 0}, {"false", "Wrote", 0o600}, {"false", "Wrote", 0o640}} {
		if step.perm == 0o640 {
			must(t, os.Chmod(dst, 0o640))
			c.Flags["force"] = "true"
		}
		c.Flags["dry-run"] = step.dry
		buf.Reset()
		check(t, c, "", 0)
		if !strings.Contains(buf.String(), step.text) {
			t.Fatal(buf.String())
		}
		info, err := os.Stat(dst)
		if step.perm == 0 {
			if !os.IsNotExist(err) {
				t.Fatal("preview wrote output")
			}
		} else if err != nil || info.Mode().Perm() != step.perm {
			t.Fatal(info, err)
		}
	}
}

func rewrite(t *testing.T, replace *strings.Replacer) string {
	t.Helper()
	raw := fixture(t, "book.epub")
	z, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
	must(t, err)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range z.File {
		r, err := f.Open()
		must(t, err)
		data, err := io.ReadAll(r)
		must(t, err)
		must(t, r.Close())
		dst, err := w.CreateHeader(&zip.FileHeader{Name: replace.Replace(f.Name), Method: zip.Store})
		must(t, err)
		_, err = io.WriteString(dst, replace.Replace(string(data)))
		must(t, err)
	}
	must(t, w.Close())
	return buf.String()
}

func TestIntegrity(t *testing.T) {
	dir := t.TempDir()
	pdf, epub := fixture(t, "book.pdf"), fixture(t, "book.epub")
	large := []byte(epub)
	i := bytes.LastIndex(large, []byte("PK\x01\x02"))
	binary.LittleEndian.PutUint32(large[i+24:], 513<<20)
	tool(t, "exit 17")
	for _, bad := range []struct{ ext, data string }{
		{"pdf", pdf[:len(pdf)-12]},
		{"pdf", strings.Split(pdf, "startxref")[0] + "startxref\n0\n%%EOF\n"},
		{"pdf", strings.Replace(pdf, "/Length ", "/Length 9999", 1)},
		{"pdf", strings.Replace(pdf, "/Size", "/Encrypt << >> /Size", 1)},
		{"pdf", strings.Replace(pdf, "/Count 1", "/Count 2", 1)},
		{"epub", epub[:len(epub)-2]},
		{"epub", string(large)},
		{"epub", strings.Replace(epub, "orange", "violet", 1)},
		{"epub", rewrite(t, strings.NewReplacer("<container", "<<<"))},
		{"epub", rewrite(t, strings.NewReplacer("full-path=\"book", "full-path=\"gone"))},
		{"epub", rewrite(t, strings.NewReplacer("idref=\"p", "idref=\"x"))},
		{"epub", rewrite(t, strings.NewReplacer("</body>", ""))},
	} {
		to := "pdf"
		if bad.ext == "pdf" {
			to = "epub"
		}
		src := writeFile(t, dir+"/bad."+bad.ext, bad.data)
		c := newCall(t, bad.ext+"-to-"+to, nil, src, dir+"/out."+to)
		for _, dry := range []string{"true", "false"} {
			c.Flags["dry-run"] = dry
			check(t, c, "CALIBRE_INPUT_INVALID", 2)
		}
	}
	src := writeFile(t, dir+"/big.epub", "")
	must(t, os.Truncate(src, (128<<20)+1))
	c := newCall(t, "epub-to-pdf", nil, src, dir+"/out.pdf")
	check(t, c, "CALIBRE_INPUT_INVALID", 2)
	writeFile(t, src, epub)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	valid := writeFile(t, dir+"/valid.pdf", pdf)
	tool(t, "/bin/head -c 1100000 /dev/zero; /bin/cp '"+valid+"' \"$2\"")
	c.Flags["dry-run"] = "true"
	for _, ext := range []string{"HTM", "XHTML", "html"} {
		writeFile(t, src, rewrite(t, strings.NewReplacer("book.opf", "BOOK.OPF", "page.xhtml", "PAGE."+ext)))
		check(t, c, "", 0)
	}
}

func TestRecipes(t *testing.T) {
	c := newCall(t, "list-recipes", nil, "", "")
	c.Args = nil
	t.Setenv("PATH", t.TempDir())
	check(t, c, contract.PrereqMissing, 78)
	tool(t, "printf 'Available recipes:\\n\\tOne\\n2 recipes available\\n'")
	check(t, c, contract.Runtime, 1)
	tool(t, "test \"$1\" = --list-recipes && test $# = 1 || exit 1; printf 'Available recipes:\\n\\tOne\\n\\tDeux\\n2 recipes available\\n'")
	out := check(t, c, "", 0)
	if out.Data.(map[string]any)["count"] != 2 {
		t.Fatal(out)
	}
	var b bytes.Buffer
	c.JSON = false
	c.Stdout = &b
	check(t, c, "", 0)
	if !strings.Contains(b.String(), "Deux") {
		t.Fatal(b.String())
	}
}

func TestCorruptRender(t *testing.T) {
	for _, ext := range []string{"epub", "pdf"} {
		dir := t.TempDir()
		from := "pdf"
		if ext == "pdf" {
			from = "epub"
		}
		input := writeFile(t, dir+"/input."+from, fixture(t, "book."+from))
		dst := writeFile(t, dir+"/output."+ext, "keep")
		broken := fixture(t, "book."+ext)
		if ext == "epub" {
			broken = rewrite(t, strings.NewReplacer("idref=\"p", "idref=\"missing"))
		} else {
			broken = strings.Split(broken, "startxref")[0] + "startxref\n0\n%%EOF\n"
		}
		stub := writeFile(t, dir+"/broken", broken)
		tool(t, "/bin/cp '"+stub+"' \"$2\"")
		c := newCall(t, from+"-to-"+ext, flags{"force": "true"}, input, dst)
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	}
}
