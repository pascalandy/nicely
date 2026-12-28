package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

// exFAT refuses hard links with ENOTSUP on macOS and EPERM on Linux.
func TestFileOutputWithoutHardLinks(t *testing.T) {
	for _, refusal := range []error{unix.ENOTSUP, unix.EPERM} {
		for _, replace := range []bool{false, true} {
			for _, kind := range []string{"new", "taken", "edited", "removed", "failed move"} {
				t.Run(fmt.Sprintf("%v/replace %t/%s", refusal, replace, kind), func(t *testing.T) {
					dir, elsewhere := t.TempDir(), t.TempDir()
					// Cleanup must stay in the output folder, never in the current one.
					t.Chdir(elsewhere)
					must(t, os.WriteFile("saved", []byte("unrelated"), 0o600))
					o := FileOutput{Path: dir + "/saved", Replace: replace}
					_, err := o.publish(t.Context(), writeSample, verifySample, func(root *os.Root) stageMoves {
						moves := rootMoves(root)
						moves.link = func(from, to string) error {
							switch kind {
							case "taken":
								must(t, root.WriteFile(to, []byte("other"), 0o600))
							case "failed move":
								must(t, root.Remove(from))
							}
							return &os.LinkError{Op: "linkat", Old: from, New: to, Err: refusal}
						}
						// Another program acts on the reservation before the last look at it.
						moves.lstat = func(name string) (fs.FileInfo, error) {
							switch kind {
							case "edited":
								must(t, root.WriteFile(name, []byte("other"), 0o600))
							case "removed":
								must(t, root.Remove(name))
							}
							return root.Lstat(name)
						}
						return moves
					})
					want, content := error(nil), "complete"
					switch kind {
					case "taken", "edited", "removed":
						want, content = fs.ErrExist, "other"
						if replace {
							want = ErrOutputChanged
						}
					case "failed move":
						want = fs.ErrNotExist
					}
					if !errors.Is(err, want) || errors.Is(err, fs.ErrPermission) {
						t.Fatalf("got %v, want %v", err, want)
					}
					if path := new(os.PathError); err != nil && (!errors.As(err, &path) || path.Path != o.Path) {
						t.Errorf("the error does not name the output: %v", err)
					}
					data, err := os.ReadFile(o.Path)
					if kind == "failed move" || kind == "removed" {
						if !errors.Is(err, fs.ErrNotExist) {
							t.Errorf("reservation left: %q %v", data, err)
						}
					} else if err != nil || string(data) != content {
						t.Errorf("output: %q %v", data, err)
					}
					if data, err := os.ReadFile("saved"); err != nil || string(data) != "unrelated" {
						t.Errorf("changed the current folder: %q %v", data, err)
					}
					if left, _ := filepath.Glob(dir + "/.ncly-*"); len(left) != 0 {
						t.Errorf("stage left: %q", left)
					}
				})
			}
		}
	}
}

func TestFileOutputKeepsOtherLinkErrors(t *testing.T) {
	o := FileOutput{Path: t.TempDir() + "/saved"}
	_, err := o.publish(t.Context(), writeSample, verifySample, func(root *os.Root) stageMoves {
		moves := rootMoves(root)
		moves.link = func(string, string) error { return unix.EIO }
		return moves
	})
	if !errors.Is(err, unix.EIO) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(o.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("reserved after an unrelated failure: %v", err)
	}
}

func TestStageEntriesLeaveOutCompanions(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(dir+"/real/child", 0o700))
	must(t, os.Symlink("real/child", dir+"/via"))
	double := companionHeader + "attributes"
	for name, data := range map[string]string{
		"out.wav": "sound", "._out.wav": double, // the companion of a real file
		"._alone":  double,                       // no file beside it
		"note.txt": "text", "._note.txt": "mine", // a tool wrote this one
		"old.txt": "text", "._old.txt": double[:8], // only the signature and version
		"empty": "", "._empty": "",
	} {
		must(t, os.WriteFile(dir+"/real/"+name, []byte(data), 0o600))
	}
	list := func(companions bool) []string {
		// The path must keep its "..", which follows the link.
		entries, err := stageEntries(dir+"/via/..", func(string) bool { return companions })
		must(t, err)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}
	want := []string{"._alone", "._empty", "._note.txt", "._old.txt", "child", "empty", "note.txt", "old.txt", "out.wav"}
	if got := list(true); !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	if got := list(false); !slices.Contains(got, "._out.wav") {
		t.Errorf("a volume with attributes lost a file of the tool: %q", got)
	}
}
