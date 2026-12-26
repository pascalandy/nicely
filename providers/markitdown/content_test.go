package markitdown

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unicode/utf16"

	"github.com/pascalandy/nicely/providers/markitdown/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type member struct{ name, text string }

func pack(t *testing.T, members ...member) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, m := range members {
		w, err := z.Create(m.name)
		if err == nil {
			_, err = w.Write([]byte(m.text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func wide(text string) string {
	b := []byte("\xff\xfe")
	for _, u := range utf16.Encode([]rune(text)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return string(b)
}

const (
	container = `<container><rootfiles><rootfile full-path="O/b.opf"/></rootfiles></container>`
	opf       = `<package><manifest><item id="c" href="c%201.xhtml"/></manifest><spine><itemref idref="c"/></spine></package>`
	chapter   = `<html><body><p>x</p></body></html>`
	mp4       = "\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00"
)

func book(t *testing.T, text string, more ...member) string {
	t.Helper()
	return pack(t, append([]member{{"META-INF/container.xml", container}, {"O/b.opf", opf}, {"O/c 1.xhtml", text}}, more...)...)
}

func locked(uri string) member {
	return member{"META-INF/encryption.xml", "<encryption xmlns:e='x'><e:EncryptedData><e:CipherData><e:CipherReference URI='" + uri + "'/></e:CipherData></e:EncryptedData></encryption>"}
}

func TestContentRefusals(t *testing.T) {
	invalid, media, limit, protected := client.CodeInvalidInput, client.CodeMediaInput, client.CodeLimitExceeded, client.CodeProtected
	deep := pack(t, member{"a.csv", "a"})
	for range 17 {
		deep = pack(t, member{"in.zip", deep})
	}
	many := make([]member, 10_001)
	for i := range many {
		many[i].name = strings.Repeat("a", i%50+1) + string(rune('a'+i%26)) + ".csv"
	}
	big := strings.Repeat("a", 33<<20)
	sealed := []byte(pack(t, member{"a.csv", "a"}))
	sealed[6] |= 1
	sealed[bytes.Index(sealed, []byte("PK\x01\x02"))+8] |= 1
	whole := pack(t, member{"a.csv", "a,b"})
	for _, tc := range []struct {
		name, text string
		code       contract.Code
	}{
		{"cut16.json", wide(`{"a":`), invalid},
		{"cut16.xml", wide("<a"), invalid},
		{"half16.csv", wide("a,b") + "x", invalid},
		{"cut.epub", book(t, chapter[:18]), invalid},
		{"gone.epub", pack(t, member{"META-INF/container.xml", container}, member{"O/b.opf", opf}), invalid},
		{"locked.epub", book(t, chapter, locked("O/c 1.XHTML")), protected},
		{"sealed.zip", string(sealed), protected},
		{"deep.zip", deep, limit},
		{"many.zip", pack(t, many...), limit},
		{"big.zip", pack(t, member{"a.csv", big}), limit},
		{"total.zip", pack(t, member{"a.csv", big[1<<20:]}, member{"b.csv", big[1<<20:]}, member{"c.csv", big[1<<20:]}, member{"d.csv", big[1<<20:]}, member{"e.csv", "a"}), limit},
		{"cut.zip", whole[:len(whole)-9], invalid},
		{"text.zip", "no archive", invalid},
		{"cut.pptx", whole, invalid},
		{"cut.xlsx", whole[:20], invalid},
		{"cut.xls", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", invalid},
		{"binary.html", "<p>\x00", invalid},
		{"film.mp4", mp4, media},
		{"film.pdf", mp4, media},
		{"photo.csv", "II*\x00", media},
		{"web.csv", "\x1a\x45\xdf\xa3", media},
		{"song.csv", "\xff\xf1\x50", media},
		{"film.zip", pack(t, member{"a.csv", "a"}, member{"b.dat", mp4}), media},
		{"named.zip", pack(t, member{"b.MOV", "a"}), media},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "exit 9\n")
			dir := t.TempDir()
			call := provider.Call{Path: "markitdown convert", Args: []string{write(t, filepath.Join(dir, tc.name), tc.text), filepath.Join(dir, "out.md")}, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestContentPasses(t *testing.T) {
	for name, text := range map[string]string{
		"good16.json": wide(`{"a": "é"}`), "good16.xml": wide("<a>é</a>"), "good.epub": book(t, chapter, locked("O/font.otf")), "drawing.epub": book(t, "<svg></svg>"),
	} {
		fake(t, says(t, "x"))
		data(t, run(t, "convert", []string{write(t, filepath.Join(t.TempDir(), name), text), filepath.Join(t.TempDir(), "out.md")}, nil))
	}
	// This text in UTF-16 has no zero byte.
	fake(t, says(t, "x"))
	data(t, run(t, "pipe", []string{write(t, filepath.Join(t.TempDir(), "a"), wide("日本語")), filepath.Join(t.TempDir(), "out.md")}, flags{"extension": "txt"}))
}

func TestRoundedNumbers(t *testing.T) {
	in := inputs(t)
	fake(t, says(t, "## S\n| 4.540123e+15 | 0.123457 | NaN | 1.5 | 0.120000 | 2026-01-02 |\n| -9.876543e+10 | 1.0e+5 | x 1.234567e+01 |"))
	for _, dry := range []string{"true", "false"} {
		out := run(t, "convert", []string{in("in.xlsx"), in("out.md")}, flags{"dry-run": dry})
		if got := data(t, out); got["rounded_numbers"] != 3 || len(out.Warnings) != 1 || out.Warnings[0].Code != client.WarnRoundedNumbers {
			t.Fatalf("dry run %s: %+v %+v", dry, got, out.Warnings)
		}
	}
}

func TestPathsAndMode(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "real/a.csv", "a,b\n")
	fake(t, says(t, table))
	args := []string{"link/../a.csv", "link/../b.md"}
	data(t, run(t, "convert", args, flags{"dry-run": "true"}))
	absent(t, "real/b.md")
	data(t, run(t, "convert", args, nil))
	if info, err := os.Stat("real/b.md"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info, err)
	}
	expect(t, run(t, "convert", []string{"file:real/a.csv", "x.md"}, nil), contract.UsageInvalid, contract.ExitUsage)
	if err := os.Mkdir("shut", 0o500); err != nil {
		t.Fatal(err)
	}
	expect(t, run(t, "convert", []string{"real/a.csv", "shut/x.md"}, nil), client.CodePermissionDenied, contract.ExitUsage)
}

func TestWriterBeforeTheWork(t *testing.T) {
	in := inputs(t)
	kept := in("kept.md")
	fake(t, says(t, table))
	script := filepath.Join(os.Getenv("PATH"), "markitdown")
	raw, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	// The other program writes while ncly asks for the version.
	changed := strings.Replace(string(raw), "= --version ]; then", "= --version ]; then echo more >> '"+kept+"';", 1)
	if err := os.WriteFile(script, []byte(changed), 0o700); err != nil { //nolint:gosec // The test runs this file.
		t.Fatal(err)
	}
	expect(t, run(t, "convert", []string{in("in.csv"), kept}, flags{"force": "true"}), client.CodeOutputConflict, contract.ExitRuntime)
	if raw, _ := os.ReadFile(kept); string(raw) != "kept\nmore\n" {
		t.Fatalf("the other writer lost its text: %q", raw)
	}
	// The same with a file that was not there at the start.
	for force, want := range map[string]contract.Verdict{"true": {Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}, "false": {Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}} {
		if err := os.Remove(kept); err != nil {
			t.Fatal(err)
		}
		expect(t, run(t, "convert", []string{in("in.csv"), kept}, flags{"force": force}), want.Lead, want.Exit)
		if raw, _ := os.ReadFile(kept); string(raw) != "more\n" {
			t.Fatalf("force %s: the other writer lost its file: %q", force, raw)
		}
	}
}

func TestWideCharsets(t *testing.T) {
	little := wide("a,b")
	big := []byte(little)
	for i := 0; i < len(big); i += 2 {
		big[i], big[i+1] = big[i+1], big[i]
	}
	for _, tc := range []struct{ text, charset, sent string }{
		{little, "UTF-16", "utf-16"},
		{string(big), "utf16", "utf-16"},
		{little, "utf-16le", "utf-16"},
		{string(big), "utf-16be", "utf-16"},
		{little[2:], "utf-16le", "utf-16le"},
		{string(big[2:]), "utf-16be", "utf-16be"},
		{little, "utf-16be", ""},
		{string(big), "utf-16le", ""},
		{little[2:], "utf-16", ""},
		{little, "latin1", ""},
		{little, "utf-8", ""},
	} {
		saved := fake(t, says(t, table))
		dir := t.TempDir()
		out := run(t, "pipe", []string{write(t, filepath.Join(dir, "a"), tc.text), filepath.Join(dir, "x.md")}, flags{"extension": "csv", "charset": tc.charset})
		if tc.sent == "" {
			expect(t, out, client.CodeInvalidInput, contract.ExitUsage)
			continue
		}
		data(t, out)
		if args, _ := os.ReadFile(saved); !strings.Contains(string(args), "--charset="+tc.sent+"\n") {
			t.Errorf("%s: %q", tc.charset, args)
		}
	}
}
