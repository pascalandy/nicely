package rename

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "rename git", []byte("opaque file data"), func(t *testing.T, data []byte) providertest.FileCase {
		dir := inFolder(t, map[string]string{"a.jpeg": string(data)})
		useFake(t, "", "")
		bin := t.TempDir()
		const fakeGit = `#!/bin/sh
case "$1" in
--version) echo 'git version 2.98.0';;
--literal-pathspecs)
  name=a.jpeg
  if [ -f a.jpg ]; then name=a.jpg; fi
  printf '100644 4a58007052a65fbc2fc3f910f2855f45a4058e74 0\t%s\000' "$name";;
mv) [ "$2" = --dry-run ];;
*) exit 2;;
esac
`
		if err := os.WriteFile(bin+"/git", []byte(fakeGit), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		return providertest.FileCase{Call: newCall(t, "git", jpg(), "a.jpeg"), Protected: []string{dir}, AllowEmpty: "Git tracks empty files", AllowCuts: "A move does not interpret file bytes", AllowTrailing: "Git preserves arbitrary trailing bytes"}
	})
}
