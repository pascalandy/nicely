package singlefile

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCollectionInputs(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	tool(t, "exit 9")
	writeFile(t, "a.html", "page")
	writeFile(t, "b.html", "page")
	for _, line := range []string{"", "https://example.com/a.html", "file://host/a.html", "a.html --browser-server=x", "a.html\na.html", "missing.html", strings.Repeat("x", 65537)} {
		c := newCall(t, "batch", nil, writeFile(t, "list", line), "out.zip")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, "out.zip")
	}
	writeFile(t, "list", "a.html\nb.html")
	writeFile(t, "a.html", `<a href="b.html">next</a>`)
	for job, input := range map[string]string{"batch": "list", "crawl": "file://" + dir + "/a.html"} {
		c := newCall(t, job, flags{"force": "true"}, input, "b.html")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, "b.html")
		c.Args[1] = writeFile(t, "out.zip", "old")
		if v := registry(t).Decide(write(t.Context(), c)); v.Lead != contract.Runtime {
			t.Fatal(v)
		}
		checkFile(t, "out.zip", "old")
		c.Flags = flags{}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, "out.zip")
	}
	if err := os.Symlink(writeFile(t, t.TempDir()+"/other.html", "outside"), "escape.html"); err != nil {
		t.Fatal(err)
	}
	c := newCall(t, "crawl", nil, writeFile(t, "a.html", `<a href="escape.html">bad</a>`), "pages.zip")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, "pages.zip")
}

func TestCollectionPublication(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, "a.html", `<script>danger()</script><a href="b%20c.html">next</a><a href="https://example.com/">remote</a>`)
	writeFile(t, "b c.html", `<a href="a.html">back</a>`)
	writeFile(t, "list", "a.html\nfile://"+filepath.ToSlash(dir)+"/b%20c.html\n")
	tool(t, `set -e
case "$1" in
 --urls-file=*) /usr/bin/grep -q 'b%20c.html --filename-template=002.html' "${1#*=}" ;;
 file://*) test "$2" = --crawl-links
  ! /usr/bin/grep -E 'danger|example.com' "${1#file://}"
  /usr/bin/grep -q '002.html' "${1#file://}" ;;
 *) exit 1 ;;
esac
for arg do case "$arg" in --output-directory=*) d=${arg#*=};; esac; done
for i in 001 002; do echo "<html><head></head><body>$i</body></html>" > "$d/$i.html"; done`)
	for job, input := range map[string]string{"batch": "list", "crawl": "a.html"} {
		c := newCall(t, job, nil, input, job+".zip")
		out := write(t.Context(), c)
		if len(out.Errors) != 0 || out.Data.(fields)["pages"] != 2 {
			t.Fatal(out)
		}
		z, err := zip.OpenReader(c.Args[1])
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != 2 || z.File[0].Name != "001.html" || z.File[1].Name != "002.html" {
			t.Fatal(z.File)
		}
		if err = z.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCollectionRejectsPartialOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, "a.html", `<a href="b.html">next</a>`)
	writeFile(t, "b.html", "end")
	writeFile(t, "list", "a.html\nb.html")
	for _, trick := range []string{"", `/bin/ln -s 001.html "$d/002.html"`, `echo '<html><head>' > "$d/002.html"`} {
		tool(t, `for arg do case "$arg" in --output-directory=*) d=${arg#*=};; esac; done
echo '<html><head></head><body>ok</body></html>' > "$d/001.html"
`+trick)
		for job, input := range map[string]string{"batch": "list", "crawl": "a.html"} {
			c := newCall(t, job, flags{"force": "true"}, input, writeFile(t, "old.zip", "original"))
			if v := registry(t).Decide(write(t.Context(), c)); v.Lead != contract.Runtime {
				t.Fatal(v)
			}
			checkFile(t, "old.zip", "original")
		}
	}
}
