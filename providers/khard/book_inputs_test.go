package khard

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestBookInputRefusals(t *testing.T) {
	fake(t, "exit 9")
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	noUID := "BEGIN:VCARD\nVERSION:3.0\nFN:NoUID\nEND:VCARD\n"
	cardA := "BEGIN:VCARD\nVERSION:3.0\nUID:dup\nFN:Alice\nEND:VCARD\n"
	cardB := "BEGIN:VCARD\nVERSION:3.0\nUID:dup\nFN:Bob\nEND:VCARD\n"
	cardOther := "BEGIN:VCARD\nVERSION:3.0\nUID:other\nFN:Carol\nEND:VCARD\n"

	cases := []struct {
		name  string
		ops   []string
		setup func(t *testing.T, src, dst string)
	}{
		{
			name: "duplicate-uid-in-source",
			ops:  []string{"remove", "move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				writeBookFile(t, src+"/b.vcf", cardB)
				writeBookFile(t, dst+"/c.vcf", cardOther)
			},
		},
		{
			name: "duplicate-uid-in-target",
			ops:  []string{"move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/c.vcf", cardOther)
				writeBookFile(t, dst+"/a.vcf", cardA)
				writeBookFile(t, dst+"/b.vcf", cardB)
			},
		},
		{
			name: "duplicate-uid-across-books",
			ops:  []string{"move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				writeBookFile(t, dst+"/b.vcf", cardB)
			},
		},
		{
			name: "missing-uid-in-source",
			ops:  []string{"remove", "move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", noUID)
				writeBookFile(t, dst+"/c.vcf", cardOther)
			},
		},
		{
			name: "missing-uid-in-target",
			ops:  []string{"move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				writeBookFile(t, dst+"/b.vcf", noUID)
			},
		},
		{
			name: "nested-dir-in-source",
			ops:  []string{"remove", "move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				if err := os.Mkdir(src+"/sub", 0o700); err != nil {
					t.Fatal(err)
				}
				writeBookFile(t, dst+"/c.vcf", cardOther)
			},
		},
		{
			name: "nested-dir-in-target",
			ops:  []string{"move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				if err := os.Mkdir(dst+"/sub", 0o700); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "non-vcf-in-source",
			ops:  []string{"remove", "move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				writeBookFile(t, src+"/notes.txt", "stray note\n")
				writeBookFile(t, dst+"/c.vcf", cardOther)
			},
		},
		{
			name: "non-vcf-in-target",
			ops:  []string{"move"},
			setup: func(t *testing.T, src, dst string) {
				writeBookFile(t, src+"/a.vcf", cardA)
				writeBookFile(t, dst+"/notes.txt", "stray note\n")
			},
		},
	}

	for _, tc := range cases {
		for _, op := range tc.ops {
			t.Run(tc.name+"/"+op, func(t *testing.T) {
				dir := t.TempDir()
				src, dst, out := dir+"/source", dir+"/target", dir+"/result"
				for _, d := range []string{src, dst} {
					if err := os.Mkdir(d, 0o700); err != nil {
						t.Fatal(err)
					}
				}
				tc.setup(t, src, dst)
				c := testCall(t, dir)
				c.Path = "khard " + op
				c.Flags = map[string]string{"force": "true"}
				if op == "move" {
					c.Args = []string{src, dst, "Alice", out}
				} else {
					c.Args = []string{src, "Alice", out}
				}
				providertest.Refuses(t, Provider, c, want, dir)
			})
		}
	}
}

func writeBookFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
