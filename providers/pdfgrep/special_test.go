package pdfgrep

import (
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestSpecialFiles expects a refusal for each pipe that a search could open.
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
		// Any pattern in --include can take the pipe. Only another exact name cannot.
		opened := map[string]bool{
			"": name != ".dot.pdf", "b.pdf": false, name: true, "*": true, "?.pdf": true, "??.pdf": true, "*.txt": true,
			"[!b].pdf": true, `[A\-Z].pdf`: true, `\[.pdf`: true, "[[:alpha:]].pdf": true,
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
	for name, excluded := range map[string]map[string]bool{
		"B.pdf":    {"B.pdf": true, "b.pdf": false, "B*": false, "?.pdf": false, `[A\-Z].pdf`: false},
		"中-é.pdf":  {"中-é.pdf": true, "*??-?.pdf": false},
		"[.pdf":    {"[.pdf": false},
		"note.txt": {"": true},
	} {
		if err := syscall.Mkfifo("pipes/"+name, 0o600); err != nil {
			t.Fatal(err)
		}
		for glob, out := range excluded {
			lists := map[string][]string{}
			if glob != "" {
				lists["exclude"] = []string{glob}
			}
			call := newCall(t, "search", flags{"recursive": "true"}, lists, "x", "pipes")
			if !out {
				refuses(t, call, refused, dir)
			} else if verdict, data := run(t, call); data["count"] != 0 {
				t.Errorf("%s without %s: %v", name, glob, verdict)
			}
		}
		if err := os.Remove("pipes/" + name); err != nil {
			t.Fatal(err)
		}
	}
	if verdict, data := run(t, newCall(t, "search", flags{"recursive": "true"}, nil, "x", "docs")); data["count"] != 0 {
		t.Errorf("links in a folder: %v", verdict)
	}
}

// TestSpecialKinds has a socket, a device, and a link before "..".
func TestSpecialKinds(t *testing.T) {
	dir := files(t)
	refused := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	tool(t, "exit 1")
	for _, folder := range []string{"sockets", "far/leaf", "far/nested", "nested"} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	socket, err := net.ListenUnix("unix", &net.UnixAddr{Name: "sockets/s.pdf", Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = socket.Close() }()
	search := func(folder string, lists map[string][]string) provider.Call {
		return newCall(t, "search", flags{"recursive": "true"}, lists, "x", folder)
	}
	refuses(t, search("sockets", nil), refused, dir)
	refuses(t, search("/dev", map[string][]string{"include": {"null"}}), refused, dir)
	if err := os.Symlink("far/leaf", "hop"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo("nested/a.pdf", 0o600); err != nil {
		t.Fatal(err)
	}
	for _, call := range []provider.Call{search("sockets", map[string][]string{"exclude": {"s.pdf"}}), search("hop/..", nil)} {
		if verdict, data := run(t, call); data["count"] != 0 {
			t.Errorf("%v: %v", call.Args, verdict)
		}
	}
	if err := syscall.Mkfifo("far/nested/a.pdf", 0o600); err != nil {
		t.Fatal(err)
	}
	refuses(t, search("hop/..", nil), refused, dir)
}

// TestSpecialHint keeps the advice from naming a form of --exclude that is refused.
func TestSpecialHint(t *testing.T) {
	files(t)
	tool(t, "exit 1")
	if err := syscall.Mkfifo("docs/draft?.pdf", 0o600); err != nil {
		t.Fatal(err)
	}
	call := newCall(t, "search", flags{"recursive": "true"}, map[string][]string{"exclude": {"draft?.pdf"}}, "x", "docs")
	out := Provider.Handlers[call.Path](t.Context(), call)
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Hint, "if it has no *, ?, [, or backslash") {
		t.Errorf("got %+v", out.Errors)
	}
}
