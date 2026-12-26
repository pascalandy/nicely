package providertest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
)

// TestScenariosLeaveNoFolder selects one scenario of two with -run, as an
// author does. The folder that testscript works in must be gone, also after a
// scenario that locked a folder and then failed.
func TestScenariosLeaveNoFolder(t *testing.T) {
	t.Parallel()
	for name, passes := range map[string]bool{"passes": true, "locks": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.v", "-test.run=^TestRootChild$/^"+name+"$")
			cmd.Env = append(os.Environ(), "NCLY_ROOT_CHILD=1", "GOTMPDIR="+root)
			out, err := cmd.CombinedOutput()
			result := "--- FAIL: TestRootChild/" + name
			if passes {
				result = "--- PASS: TestRootChild/" + name
			}
			if (err == nil) != passes || !strings.Contains(string(out), result) {
				t.Fatalf("the child: error %v, want %q\n%s", err, result, out)
			}
			left, err := os.ReadDir(root)
			if err != nil || len(left) != 0 {
				t.Fatalf("the run left %v, error %v, want an empty folder\n%s", left, err, out)
			}
		})
	}
}

// TestRootChild runs two scenarios when TestScenariosLeaveNoFolder starts it.
func TestRootChild(t *testing.T) {
	if os.Getenv("NCLY_ROOT_CHILD") == "" {
		t.Skip("runs only as the child of TestScenariosLeaveNoFolder")
	}
	dir := t.TempDir()
	for name, script := range map[string]string{
		"passes": "exists .\n",
		"locks":  "mkdir locked\ncp file locked/file\nchmod 000 locked\nexists missing\n-- file --\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".txtar"), []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runScripts(t, testscript.Params{Dir: dir})
}
