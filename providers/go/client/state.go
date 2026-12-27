package client

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/wrap"
)

func configure(p *wrap.Program, words, dir string) {
	switch words {
	case "mod verify", "clean -modcache":
		p.Env["GOMODCACHE"] = filepath.Join(dir, "modcache")
	case "clean -i":
		p.Env["GOBIN"] = filepath.Join(dir, "bin")
	case "clean -cache", "clean -testcache":
		p.Env["GOCACHE"] = filepath.Join(dir, "gocache")
	}
	if strings.HasPrefix(words, "env -w") || strings.HasPrefix(words, "env -u") {
		p.Env["GOENV"] = filepath.Join(dir, "go.env")
		p.Env["CGO_ENABLED"] = ""
	}
}

func artifacts(words, dir string) bool {
	var name string
	switch words {
	case "build -o program .":
		name = "program"
	case "test -c -o tests .":
		name = "tests"
	case "install .":
		entries, err := os.ReadDir(filepath.Join(dir, "bin"))
		if err != nil || len(entries) != 1 {
			return false
		}
		name = filepath.Join("bin", entries[0].Name())
	default:
		return true
	}
	path := filepath.Join(dir, name)
	info, err := buildinfo.ReadFile(path)
	return err == nil && strings.HasPrefix(info.GoVersion, "go") && info.Path != ""
}

// Go initializes all cache buckets before clearing fuzz data. Move only the
// copied fuzz subtree into the disposable cache so those buckets stay private.
func stageFuzz(dir, cache string) error {
	src := filepath.Join(dir, "gocache", "fuzz")
	if _, err := os.Stat(src); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return err
	}
	// stagedreplace: The copied fuzz subtree moves into a disposable cache before Go runs.
	return os.Rename(src, filepath.Join(cache, "fuzz"))
}
