package pdfgrep

import (
	"os"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestSpecialFiles compares which pipe a search would open with the globs that sources/pdfgrep-globs.txt shows.
func TestSpecialFiles(t *testing.T) {
	dir := files(t)
	if err := os.Mkdir("pipes", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, link := range [][2]string{{"pipes", "alias"}, {"../pipes/B.pdf", "docs/link.pdf"}, {"../pipes", "docs/folder"}} {
		if err := os.Symlink(link[0], link[1]); err != nil {
			t.Fatal(err)
		}
	}
	refused := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	tool(t, "exit 1")
	for _, name := range []string{"B.pdf", "é.pdf", "[.pdf", ".dot.pdf"} {
		if err := syscall.Mkfifo("pipes/"+name, 0o600); err != nil {
			t.Fatal(err)
		}
		opened := map[string]bool{
			"": name != ".dot.pdf", "*": name != ".dot.pdf", "?.pdf": name != ".dot.pdf", ".*": name == ".dot.pdf",
			"[!b].pdf": name != ".dot.pdf", "[^B].pdf": name == "é.pdf" || name == "[.pdf", `\[.pdf`: name == "[.pdf",
			"[[:alpha:]].pdf": name == "B.pdf" || name == "é.pdf", "[A-Z].pdf": name == "B.pdf", "[]B].pdf": name == "B.pdf",
			`[\B].pdf`: name == "B.pdf", "b.pdf": false,
			// These forms are too rare to read, so the pipe is refused.
			"[[.B.]].pdf": name != ".dot.pdf", "[.pdf": name != ".dot.pdf",
		}
		for glob, want := range opened {
			for _, folder := range []string{"pipes", "alias"} {
				given := map[string][]string{}
				if glob != "" {
					given["include"] = []string{glob}
				}
				call := newCall(t, "search", flags{"recursive": "true"}, given, "x", folder)
				if want {
					refuses(t, call, refused, dir)
				} else if verdict, data := run(t, call); data["count"] != 0 {
					t.Errorf("%s, %s in %s: %v", name, glob, folder, verdict)
				}
			}
		}
		if err := os.Remove("pipes/" + name); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo("pipes/B.pdf", 0o600); err != nil {
		t.Fatal(err)
	}
	without := func(glob string) provider.Call {
		return newCall(t, "search", flags{"recursive": "true"}, map[string][]string{"exclude": {glob}}, "x", "pipes")
	}
	for _, glob := range []string{"[!b].pdf", "B*"} {
		if verdict, data := run(t, without(glob)); data["count"] != 0 {
			t.Errorf("%s: %v", glob, verdict)
		}
	}
	refuses(t, without("b.pdf"), refused, dir)
	if verdict, data := run(t, newCall(t, "search", flags{"recursive": "true"}, nil, "x", "docs")); data["count"] != 0 {
		t.Errorf("links in a folder: %v", verdict)
	}
}
