package pdftk

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/pdftk/client"
)

// TestLiveJava runs the real pdftk for the jobs that the sandbox of just distill verify cannot run, because
// Java reads java.security from /etc for them. It gives no receipt, so these jobs stay blocked in progress.toml.
func TestLiveJava(t *testing.T) {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the real pdftk")
	}
	if _, err := exec.LookPath("pdftk"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	writeFile(t, "a.pdf", realPDF("A1", "A2", "A3"))
	writeFile(t, "b.pdf", realPDF("B1", "B2"))
	writeFile(t, "own.txt", "own\n")
	writeFile(t, "usr.txt", "usr\n")
	writeFile(t, "bad.txt", "bad\n")
	if err := os.Mkdir("pages", 0o700); err != nil {
		t.Fatal(err)
	}
	do := func(verb string, f flags, args ...string) fields {
		t.Helper()
		v, data := run(t, newCall(t, verb, f, args...))
		if v.Exit != 0 {
			t.Fatalf("%s %v: %+v", verb, args, v)
		}
		return data
	}
	for output, tc := range map[string]struct {
		verb  string
		flags flags
		want  string
	}{
		"all.pdf":   {"cat", nil, "A1 A2 A3 B1 B2"},
		"part.pdf":  {"cat", flags{"range": "Bend-1,A1-3~2"}, "B2 B1 A1 A3"},
		"mixed.pdf": {"shuffle", flags{"range": "A,Bend-1"}, "A1 B2 A2 B1 A3"},
		"plain.pdf": {"shuffle", nil, "A1 B1 A2 B2 A3"},
	} {
		do(tc.verb, tc.flags, output, "a.pdf", "b.pdf")
		if got := texts(t, output); got != tc.want {
			t.Errorf("%s: %s", output, got)
		}
	}
	if data := do("burst", flags{"pattern": "p%02d.pdf"}, "a.pdf", "pages"); data["count"] != 3 || names(t, "pages") != "p01.pdf p02.pdf p03.pdf" || texts(t, "pages/p02.pdf") != "A2" {
		t.Errorf("%v %s", data, names(t, "pages"))
	}
	both := flags{"owner-password-file": "own.txt", "user-password-file": "usr.txt", "allow": "Printing"}
	if data := do("encrypt", both, "a.pdf", "aes.pdf"); data["revision"] != 4 || data["permissions"] != -1852 || strings.Contains(readFile(t, "aes.pdf"), "(A1)") {
		t.Errorf("%v", data)
	}
	for strength, revision := range map[string]int{"40bit": 2, "128bit": 3} {
		if data := do("encrypt", flags{"owner-password-file": "own.txt", "strength": strength}, "a.pdf", strength); data["revision"] != revision {
			t.Errorf("%v", data)
		}
	}
	for file, restricted := range map[string]bool{"own.txt": false, "usr.txt": true} {
		data := do("decrypt", flags{"password-file": file}, "aes.pdf", file+".pdf")
		if data["restricted_input"] != restricted || texts(t, file+".pdf") != "A1 A2 A3" {
			t.Errorf("%s: %v %s", file, data, texts(t, file+".pdf"))
		}
	}
	if v, _ := run(t, newCall(t, "decrypt", flags{"password-file": "bad.txt"}, "aes.pdf", "x")); v != refusal(client.CodePasswordWrong) {
		t.Errorf("%+v", v)
	}
	if v, _ := run(t, newCall(t, "info", nil, "aes.pdf")); v != refusal(client.CodePasswordRequired) {
		t.Errorf("%+v", v)
	}
}

// realPDF gives one page for each text, in a content stream without compression.
func realPDF(pages ...string) string {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", ""}
	kids := []string{}
	for i, text := range pages {
		stream := "BT (" + text + ") Tj ET"
		kids = append(kids, strconv.Itoa(3+2*i)+" 0 R")
		objects = append(objects, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Contents "+strconv.Itoa(4+2*i)+" 0 R >>",
			"<< /Length "+strconv.Itoa(len(stream))+" >>\nstream\n"+stream+"\nendstream")
	}
	objects[1] = "<< /Type /Pages /Count " + strconv.Itoa(len(pages)) + " /Kids [" + strings.Join(kids, " ") + "] >>"
	out, table := "%PDF-1.4\n", "0000000000 65535 f \n"
	for i, object := range objects {
		offset := strconv.Itoa(len(out))
		table += strings.Repeat("0", 10-len(offset)) + offset + " 00000 n \n"
		out += strconv.Itoa(i+1) + " 0 obj\n" + object + "\nendobj\n"
	}
	size := strconv.Itoa(len(objects) + 1)
	return out + "xref\n0 " + size + "\n" + table + "trailer\n<< /Size " + size + " /Root 1 0 R >>\nstartxref\n" + strconv.Itoa(len(out)) + "\n%%EOF\n"
}

var shown = regexp.MustCompile(`\((\w+)\) Tj`)

// texts gives the text of each page in the order of the page tree. A page and its stream have their own objects.
func texts(t *testing.T, path string) string {
	t.Helper()
	data := readFile(t, path)
	object := func(number string) string {
		_, rest, _ := strings.Cut(data, "\n"+number+" 0 obj")
		body, _, _ := strings.Cut(rest, "endobj")
		return body
	}
	kids := regexp.MustCompile(`/Kids\s*\[([^\]]+)\]`).FindStringSubmatch(data)
	if kids == nil {
		t.Fatalf("%s has no pages", path)
	}
	out := []string{}
	for kid := range slices.Values(strings.Split(kids[1], " 0 R")) {
		if kid = strings.TrimSpace(kid); kid == "" {
			continue
		}
		contents := regexp.MustCompile(`/Contents (\d+) 0 R`).FindStringSubmatch(object(kid))
		if contents == nil {
			t.Fatalf("%s: page %s has no contents", path, kid)
		}
		if text := shown.FindStringSubmatch(object(contents[1])); text != nil {
			out = append(out, text[1])
		}
	}
	return strings.Join(out, " ")
}
