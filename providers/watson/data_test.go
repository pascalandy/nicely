package watson

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/watson/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func refused(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

// TestDamagedFrames gives the same damaged file as the records and as the input of a merge.
func TestDamagedFrames(t *testing.T) {
	for name, text := range map[string]string{
		"emptied": "", "blank": " \n", "null": "null", "object": "{}",
		"end before start": `[[1796119200,1796115600,"web","aaaa1111",[],1796119200]]`,
		"one ID twice":     "[" + first + "," + first + "]",
		"null tag":         `[[1796115600,1796119200,"web","aaaa1111",["qa",null],1796119200]]`,
		"tags as text":     `[[1796115600,1796119200,"web","aaaa1111","qa",1796119200]]`,
		"change as text":   `[[1796115600,1796119200,"web","aaaa1111",[],"not-a-date"]]`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, two, "")
			fake(t, "exit 9")
			other := write(t, filepath.Join(t.TempDir(), "other"), text)
			check(t, newCall(t, "watson merge", dir, other), refused(client.CodeInvalidInput), dir)
			write(t, filepath.Join(dir, "frames"), text)
			check(t, newCall(t, "watson log", dir), refused(client.CodeInvalidData))
			check(t, newCall(t, "watson start", dir, "web"), refused(client.CodeInvalidData), dir)
		})
	}
}

func TestDamagedState(t *testing.T) {
	for _, text := range []string{"", "\n", "[]", `{"project":"web"}`, `{"project":"web","start":1796200000,"tags":[null]}`} {
		dir := folder(t, two, "")
		fake(t, "exit 9")
		write(t, filepath.Join(dir, "state"), text)
		check(t, newCall(t, "watson status", dir), refused(client.CodeInvalidData))
		check(t, newCall(t, "watson stop", dir), refused(client.CodeInvalidData), dir)
	}
}

func TestDataFolder(t *testing.T) {
	root := t.TempDir()
	link := func(target, name string) string {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(root, name)
	}
	loop, file := link("loop", "loop"), write(t, filepath.Join(root, "file"), "x")
	broken, piped, large := folder(t, "", ""), folder(t, "", ""), folder(t, "", "")
	if err := os.Symlink("nowhere", filepath.Join(broken, "frames")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(piped, "frames"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(write(t, filepath.Join(large, "frames"), "["), 64_000_001); err != nil {
		t.Fatal(err)
	}
	fake(t, "exit 9")
	for path, code := range map[string]contract.Code{
		loop: contract.UsageInvalid, loop + "/x": contract.UsageInvalid, file + "/x": contract.UsageInvalid,
		filepath.Join(root, strings.Repeat("n", 256)): contract.UsageInvalid,
		broken: client.CodeInvalidData, piped: contract.UsageInvalid, large: contract.UsageInvalid,
	} {
		check(t, newCall(t, "watson status", path), refused(code))
		check(t, newCall(t, "watson start", path, "web"), refused(code), root)
	}
}

// TestFolderOfNewData proves the rule for the parent of a new folder, with the flag and with the variable, and the private mode.
func TestFolderOfNewData(t *testing.T) {
	folder(t, "", "")
	root := t.TempDir()
	fake(t, saves("state", running))
	for _, byFlag := range []bool{true, false} {
		call := func(path string) contract.Outcome {
			c := newCall(t, "watson start", path, "web")
			if !byFlag {
				delete(c.Flags, "data")
				t.Setenv("WATSON_DIR", path)
			}
			return run(t, c)
		}
		if v := registry(t).Decide(call(root + "/none/new")); v != refused(client.CodeFolderNotFound) {
			t.Fatalf("got %+v", v)
		}
		path := filepath.Join(root, map[bool]string{true: "flag", false: "variable"}[byFlag])
		if out := call(path + "/"); len(out.Errors) != 0 {
			t.Fatalf("got %+v", out)
		}
		if info, err := os.Stat(path + "/state"); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%v, %v", info, err)
		}
	}
}

func TestNamesAndTimes(t *testing.T) {
	dir := folder(t, two, "")
	fake(t, "exit 9")
	for _, name := range []string{" web", "web ", "a\nb", "a\x00b", ""} {
		check(t, newCall(t, "watson start", dir, name), refused(contract.UsageInvalid), dir)
	}
	// Go reads TZ once, at its start.
	zone, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = zone
	defer func() { time.Local = old }()
	call := newCall(t, "watson start", dir, "web")
	call.Flags["at"] = "2026-03-08 02:30"
	check(t, call, refused(contract.UsageInvalid), dir)
}
