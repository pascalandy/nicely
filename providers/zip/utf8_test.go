package zip

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"testing"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestEditMemberNames(t *testing.T) {
	for name, flag := range map[string]uint16{"café.txt": 0x800, "cafe.txt": 0} {
		for _, op := range []string{"change", "remove"} {
			t.Run(op+"/"+name, func(t *testing.T) {
				body := `[ "$1" != -UN=N ] || exit 10
`
				if flag != 0 {
					body = `[ "$1" = -UN=N ] || exit 11
shift
`
				}
				c := setup(t, body+`case "$2" in
-d) /bin/cp result.zip "$3" ;;
-r) /bin/cp result.zip "$4" ;;
*) exit 12 ;;
esac`)
				c.Path = "zip " + op
				c.Args = []string{"in.zip", "out.zip", name}
				input := memberArchive(t, map[string]string{name: "initial", "b.txt": "keep\x00"}, false)
				want := map[string]string{"b.txt": "keep\x00"}
				if op == "change" {
					want[name] = "changed"
				}
				// Zip 3.0 drops the flag on the staged output with -UN=N.
				if err := os.WriteFile("result.zip", memberArchive(t, want, true), 0o600); err != nil {
					t.Fatal(err)
				}
				sources := map[string]string{"in.zip": string(input), name: "changed", "occupied.zip": "other"}
				for n, data := range sources {
					if err := os.WriteFile(n, []byte(data), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Link("in.zip", "alias.zip"); err != nil {
					t.Fatal(err)
				}
				sources["alias.zip"] = string(input)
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
		if !ok || (f.Flags&0x800 != 0) != (len(f.Name) != utf8.RuneCountInString(f.Name)) {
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

func memberArchive(t *testing.T, entries map[string]string, unflagged bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range entries {
		dst, err := w.CreateHeader(&zip.FileHeader{Name: name, NonUTF8: unflagged})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(dst, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadUTF8Names(t *testing.T) {
	c := setup(t, `[ "$2" = -UU ] || exit 10
case "$1" in
-Z1) echo café.txt ;;
-p) printf content ;;
-n) printf content > "$6/café.txt" ;;
*) exit 11 ;;
esac`)
	if err := os.WriteFile("in.zip", memberArchive(t, map[string]string{"café.txt": "content"}, false), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for op, args := range map[string][]string{"list": {"in.zip"}, "entry": {"in.zip", "café.txt"}, "extract": {"in.zip", "out"}} {
		c.Path, c.Args = "zip "+op, args
		if v := m.Registry().Decide(handle(t.Context(), c)); v.Exit != 0 {
			t.Errorf("%s: %v", op, v)
		}
	}
}
