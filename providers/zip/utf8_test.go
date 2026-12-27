package zip

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestEditMemberNames(t *testing.T) {
	if _, err := exec.LookPath("zip"); err != nil {
		t.Skip("requires Info-ZIP")
	}
	path := os.Getenv("PATH")
	for name, flag := range map[string]uint16{"café.txt": 0x800, "cafe.txt": 0} {
		for _, op := range []string{"change", "remove"} {
			t.Run(op+"/"+name, func(t *testing.T) {
				c := setup(t, "exit 1")
				t.Setenv("PATH", path)
				c.Path = "zip " + op
				c.Args = []string{"in.zip", "out.zip", name}
				var buf bytes.Buffer
				w := zip.NewWriter(&buf)
				for n, data := range map[string]string{name: "initial", "b.txt": "keep\x00"} {
					h := &zip.FileHeader{Name: n}
					dst, err := w.CreateHeader(h)
					if err != nil {
						t.Fatal(err)
					}
					if n == name && h.Flags&0x800 != flag {
						t.Fatal(h.Flags)
					}
					if _, err = io.WriteString(dst, data); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				sources := map[string]string{"in.zip": buf.String(), name: "changed", "occupied.zip": "other"}
				for n, data := range sources {
					if err := os.WriteFile(n, []byte(data), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Link("in.zip", "alias.zip"); err != nil {
					t.Fatal(err)
				}
				sources["alias.zip"] = buf.String()
				m, err := contract.ParseManifest(manifest, "")
				if err != nil {
					t.Fatal(err)
				}
				for _, dest := range []string{"alias.zip", "occupied.zip", "out.zip"} {
					c.Args[1] = dest
					for _, dry := range []string{"true", "false"} {
						c.Flags = map[string]string{"dry-run": dry}
						v := m.Registry().Decide(handle(t.Context(), c))
						want := contract.Code("")
						if dest == "alias.zip" {
							want = "ZIP_INVALID_INPUT"
						} else if dest == "occupied.zip" && dry == "false" {
							want = contract.ConfirmationRequired
						}
						if v.Lead != want {
							t.Fatalf("%s dry=%s: %v", dest, dry, v)
						}
						for n, data := range sources {
							if b, e := os.ReadFile(n); e != nil || string(b) != data {
								t.Fatalf("changed %s", n)
							}
						}
						if dry == "true" {
							if _, e := os.Lstat("out.zip"); !os.IsNotExist(e) {
								t.Fatal("published during dry run")
							}
						}
					}
				}
				want := map[string]string{"b.txt": "keep\x00"}
				if op == "change" {
					want[name] = "changed"
				}
				checkMembers(t, want)
			})
		}
	}
}

func checkMembers(t *testing.T, want map[string]string) {
	t.Helper()
	z, err := zip.OpenReader("out.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = z.Close() }()
	for _, f := range z.File {
		data, ok := want[f.Name]
		if !ok || f.NonUTF8 {
			t.Fatalf("unexpected or misencoded entry %q", f.Name)
		}
		delete(want, f.Name)
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if r.Close() != nil || err != nil || string(b) != data {
			t.Fatalf("wrong contents for %q", f.Name)
		}
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}
