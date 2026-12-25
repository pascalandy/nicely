package sevenzip

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// A set of one volume cannot change. A wim in one file can, although 7z gives it the volume number 1.
func TestWimChangesAndTarTakesNoPassword(t *testing.T) {
	dir := t.TempDir()
	archive, secret := put(t, filepath.Join(dir, "x"), "archive"), put(t, filepath.Join(dir, "secret"), "word\n")
	list := func(head string) string {
		return `if [ "$1" = l ]; then printf '\n--\n` + head + `\n\n----------\nPath = a\nSize = 0\n\n'; exit 0; fi`
	}
	dry := flags{"force": "true", "dry-run": "true"}
	for head, want := range map[string]contract.Code{`Type = wim\nVolumes = 1`: "", `Type = Split\nVolumes = 1\n--\nType = 7z`: client.CodeUnsupportedChange, `Type = wim\nVolumes = 2`: client.CodeUnsupportedChange} {
		tool(t, list(head))
		if got := verdict(t, provider.Call{Path: "sevenzip delete", Args: []string{archive, "a"}, Flags: dry, JSON: true}); got.Lead != want {
			t.Errorf("%s: %+v", head, got)
		}
	}
	tool(t, list(`Type = tar`))
	for _, value := range []string{"true", "false"} {
		call := provider.Call{Path: "sevenzip update", Args: []string{archive, secret}, Flags: flags{"force": "true", "password-file": secret, "dry-run": value}, JSON: true}
		if got := verdict(t, call); got.Lead != contract.UsageInvalid {
			t.Errorf("a password for a tar, dry=%s: %+v", value, got)
		}
	}
}

// 7z gives a wim one entry for each folder above a new name, also for a folder that the rename took away.
func TestWimRenamePlansTheNewFolders(t *testing.T) {
	archive := put(t, filepath.Join(t.TempDir(), "x"), "archive")
	tool(t, `if [ "$1" = l ]; then printf '\n--\nType = wim\nVolumes = 1\n\n----------\nPath = d\nSize = 0\nFolder = +\n\nPath = d/f\nSize = 1\nFolder = -\n\n'; exit 0; fi`)
	for to, want := range map[string]int{"d/sub": 3, "e": 2, "n/m/e": 4, "d2/sub": 3} {
		call := provider.Call{Path: "sevenzip rename", Args: []string{archive, "d", to}, Flags: flags{"force": "true", "dry-run": "true"}, JSON: true, Printer: printer(t)}
		data, _ := Provider.Handlers[call.Path](t.Context(), call).Data.(map[string]any)
		if data["entries_after"] != want {
			t.Errorf("%s: %v entries, want %d", to, data["entries_after"], want)
		}
	}
}

// 7z adds the folders above an input to a wim, and to no other format.
func TestWimHoldsTheFoldersAboveAnInput(t *testing.T) {
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.txt"), "hello")
	tool(t, `if [ "$1" = t ]; then printf '\nEverything is Ok\n\nFolders: 3\nFiles: 2\nSize:       13\n'; exit 0; fi`)
	for name, want := range map[string]contract.Code{"o.wim": "", "o.7z": contract.Runtime, "o.zip": contract.Runtime, "o.tar": contract.Runtime} {
		if got := verdict(t, provider.Call{Path: "sevenzip create", Args: []string{filepath.Join(dir, name), in}, JSON: true}); got.Lead != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
