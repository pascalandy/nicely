package live

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The name of a program selects a file in a trusted folder, so it can never be a path, a hidden file or an option.
func TestProgramNames(t *testing.T) {
	for name, want := range map[string]bool{
		"qpdf": true, "7z": true, "heif-dec": true, "todo.sh": true, "czkawka_cli": true, "a.b_c-d": true,
		"todo/sh": false, "/usr/bin/todo.sh": false, "../todo.sh": false, "..": false, "todo..sh": false, ".": false,
		".todo.sh": false, "-todo.sh": false, "_todo": false, "todo.": false, "": false,
		"todo sh": false, " todo.sh": false, "todo\tsh": false, "todo\x00sh": false, "todo.sh\n": false, "Todo.sh": false,
	} {
		if got := programName.MatchString(name); got != want {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
		if want {
			continue
		}
		err := safeLocal(Binding{Executable: name}, Plan{Program: "/usr/bin/sh"})
		if err == nil || !strings.Contains(err.Error(), "approved executable") {
			t.Errorf("%q: selected a file: %v", name, err)
		}
	}
	// The whole name selects the file: todo is not todo.sh.
	dir := t.TempDir()
	for _, name := range []string{"todo", "todo.sh", "czkawka_cli"} {
		put(t, filepath.Join(dir, name), "#!/bin/sh\n")
		must(t, os.Chmod(filepath.Join(dir, name), 0o700))
	}
	for _, name := range []string{"todo.sh", "czkawka_cli"} {
		must(t, installedIn([]string{dir}, Binding{Executable: name}, Plan{Program: filepath.Join(dir, name)}))
		if installedIn([]string{dir}, Binding{Executable: name}, Plan{Program: filepath.Join(dir, "todo")}) == nil {
			t.Errorf("accepted todo as %s", name)
		}
	}
	// A dot in the name matches only a dot in the output of the program.
	for text, want := range map[string]string{"Ispell 3.2.06 (but really todo.sh 2.15.0)": "2.15.0", "Ispell 3.2.06 (but really todoxsh 2.15.0)": "3.2.06"} {
		if got := versionIn(text, "todo.sh"); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
