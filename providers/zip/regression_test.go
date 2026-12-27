package zip

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func makeArchive(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInvalidArchive(t *testing.T) {
	c := setup(t, "exit 0")
	good := makeArchive(t, "ok", []byte("original"))
	for name, b := range map[string][]byte{
		"short": good[:len(good)-1], "crc": bytes.Replace(good, []byte("original"), []byte("modified"), 1),
		"prefix": append([]byte("x"), good...), "suffix": append(bytes.Clone(good), 'x'),
		"traversal": makeArchive(t, "../item", nil), "dash": makeArchive(t, "-item", nil),
		"size": bytes.Clone(good), "encrypted": bytes.Clone(good),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "size" {
				b[18] = 99
			}
			if name == "encrypted" {
				b[bytes.Index(b, []byte("PK\x01\x02"))+8] |= 1
			}
			if err := os.WriteFile("a.zip", b, 0o600); err != nil {
				t.Fatal(err)
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "ZIP_INVALID_INPUT", Exit: 2}, "a.zip")
		})
	}
}

func TestInvalidTargets(t *testing.T) {
	c := setup(t, "exit 0")
	want := contract.Verdict{Lead: "ZIP_INVALID_INPUT", Exit: 2}
	c.Args[1] = "a.zip/out"
	providertest.Refuses(t, Provider, c, want, "a.zip")
	c.Path = "zip remove"
	c.Args = []string{"a.zip", "out.zip", "note"}
	providertest.Refuses(t, Provider, c, want, "a.zip")
	if err := os.Mkdir("dir.zip", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.zip", "link.zip"); err != nil {
		t.Fatal(err)
	}
	c.Path = "zip create"
	for _, target := range []string{"dir.zip", "link.zip", "missing/out.zip", "missing/../out.zip"} {
		c.Args = []string{target, "a.zip"}
		providertest.Refuses(t, Provider, c, want, "a.zip")
	}
}

func TestEntryOutput(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		size, exit int
	}{
		{"empty", "exit 0", 0, 0},
		{"truncated", "exit 0", 4, 1},
		{"limit", "/bin/cat payload", 1000000, 0},
		{"oversize", "exit 0", 1000001, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := setup(t, tc.body)
			data := bytes.Repeat([]byte("a"), tc.size)
			if err := os.WriteFile("payload", data, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile("a.zip", makeArchive(t, "note", data), 0o600); err != nil {
				t.Fatal(err)
			}
			c.Path = "zip entry"
			c.Args[1] = "note"
			c.JSON = false
			var out bytes.Buffer
			c.Stdout = &out
			m, err := contract.ParseManifest(manifest, "")
			if err != nil {
				t.Fatal(err)
			}
			v := m.Registry().Decide(handle(t.Context(), c))
			if int(v.Exit) != tc.exit || (tc.size == 0 && out.Len() != 0) {
				t.Fatalf("exit %d, output size %d", v.Exit, out.Len())
			}
		})
	}
}

func TestPrivateExtraction(t *testing.T) {
	c := setup(t, `/bin/mkdir "$5/sub"
 : > "$5/note"
 /bin/chmod 666 "$5/note"
 /bin/chmod 777 "$5/sub"`)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if v := m.Registry().Decide(handle(t.Context(), c)); v.Exit != 0 {
		t.Fatal(v)
	}
	for _, p := range []string{"out", "out/note", "out/sub"} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s: %v", p, info.Mode())
		}
	}
}

func TestPublication(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       contract.Code
	}{
		{"confirmation", "exit 0", contract.ConfirmationRequired},
		{"competing writer", `/bin/cp fixture "$4"; echo other > out.zip`, "ZIP_OUTPUT_EXISTS"},
		{"truncated", `echo partial > "$4"`, contract.Runtime},
		{"wrong contents", `/bin/cp wrong "$4"`, contract.Runtime},
		{"valid", `/bin/cp fixture "$4"`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := setup(t, tc.body)
			c.Path = "zip create"
			c.Args = []string{"out.zip", "input"}
			var out bytes.Buffer
			c.JSON = false
			c.Stdout = &out
			for n, b := range map[string][]byte{"input": []byte("ok"), "fixture": makeArchive(t, "input", []byte("ok")), "wrong": makeArchive(t, "input", []byte("no"))} {
				if err := os.WriteFile(n, b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "confirmation" {
				if err := os.WriteFile("out.zip", []byte("other\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			m, err := contract.ParseManifest(manifest, "")
			if err != nil {
				t.Fatal(err)
			}
			v := m.Registry().Decide(handle(t.Context(), c))
			if v.Lead != tc.want {
				t.Fatal(v)
			}
			b, err := os.ReadFile("out.zip")
			switch tc.want {
			case contract.Runtime:
				if !os.IsNotExist(err) {
					t.Fatal("published invalid data")
				}
			case "":
				if err != nil || out.String() != "create completed (one entry).\n" {
					t.Fatalf("%v %q", err, out.String())
				}
			default:
				if string(b) != "other\n" {
					t.Fatal("overwrote destination")
				}
			}
		})
	}
}
