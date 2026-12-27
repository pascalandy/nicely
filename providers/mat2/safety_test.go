package mat2

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestAmbiguousCSS(t *testing.T) {
	c := fixture(t, "exit 1")
	c.Flags = map[string]string{"force": "true"}
	for _, src := range []string{`a::before{content:"/*literal*/"}`, `a{content:'/*literal*/'}`, `a{background:url(https://example.com/*literal*/)}`, `a{content:\/*literal*/}`, `a{width:1/**/px}`, `a/**/b{}`, `a/**//**/b{}`} {
		for _, ext := range []string{".css", ".zip"} {
			data := []byte(src)
			if ext == ".zip" {
				var buf bytes.Buffer
				z := zip.NewWriter(&buf)
				w, err := z.Create("a.css")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = w.Write(data); err != nil {
					t.Fatal(err)
				}
				if err = z.Close(); err != nil {
					t.Fatal(err)
				}
				data = buf.Bytes()
			}
			c.Args = []string{"source" + ext, "saved" + ext}
			if err := os.WriteFile(c.Args[0], data, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(c.Args[1], []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, job := range []string{"clean", "inplace"} {
				c.Path = "mat2 " + job
				if job == "inplace" {
					c.Args = c.Args[:1]
				}
				providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, ".")
			}
		}
	}
}
