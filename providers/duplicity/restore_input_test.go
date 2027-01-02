package duplicity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRestoreUsesRepositoryDirectory(t *testing.T) {
	for _, outcome := range []string{"success", "failure"} {
		t.Run(outcome, func(t *testing.T) {
			record := filepath.Join(t.TempDir(), "input")
			script := `pwd -P > "` + record + `"
for arg in "$@"; do
 case "$arg" in file://*) printf '%s\n' "$arg" >> "` + record + `" ;; esac
done
`
			if outcome == "failure" {
				script += "exit 1"
			} else {
				script += `printf restored > "$arg/item"
echo 'Duplicity backup complete.'`
			}
			c, dir := fixture(t, script)
			t.Chdir(dir)
			c.Args[0] = "./-repo"
			c.Args[1] = "new"
			before, err := os.Stat(".")
			if err != nil {
				t.Fatal(err)
			}
			result := handle(t.Context(), c)
			after, err := os.Stat(".")
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("working directory not restored: %v", err)
			}
			if outcome == "success" {
				if data, err := os.ReadFile("new/item"); err != nil || string(data) != "restored" {
					t.Fatalf("restore: %q %v %+v", data, err, result)
				}
			} else if len(result.Errors) != 1 || result.Errors[0].Code != contract.Runtime {
				t.Fatalf("failure: %+v", result)
			} else if _, err := os.Lstat("new"); !os.IsNotExist(err) {
				t.Fatalf("unexpected output: %v", err)
			}
			data, err := os.ReadFile(record)
			if err != nil {
				t.Fatal(err)
			}
			cwd, uri, ok := strings.Cut(strings.TrimSpace(string(data)), "\n")
			repo, err := os.Stat("-repo")
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.Stat(cwd)
			if !ok || err != nil || !os.SameFile(repo, got) || uri != "file://." {
				t.Fatalf("restore does not read from the open repository: %q", data)
			}
		})
	}
}
