package client

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func incomplete(c provider.Call) *contract.Outcome {
	return refusal(c, "UV_INCOMPLETE_ENVIRONMENT", "incomplete")
}

// Follow interpreter links (often outside the environment) for stat only.
func executable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0
}

func virtualEnvironment(path string) bool {
	cfg, err := os.Lstat(filepath.Join(path, "pyvenv.cfg"))
	return err == nil && cfg.Mode().IsRegular() && cfg.Size() > 0 && executable(filepath.Join(path, "bin", "python"))
}

// A bare metadata directory can be empty. Never fall back to treating a
// damaged virtual environment as an empty metadata directory.
func metadataSite(root *os.Root) (string, bool) {
	for _, marker := range []string{"pyvenv.cfg", "bin", "lib"} {
		if _, err := root.Lstat(marker); os.IsNotExist(err) {
			continue
		}
		sites, err := fs.Glob(root.FS(), "lib/python*/site-packages")
		if err != nil || len(sites) != 1 || !virtualEnvironment(root.Name()) {
			return "", false
		}
		return sites[0], true
	}
	return ".", true
}

// Parse the same private receipt uv will read. Check both the environment's
// launcher and its published entry point without invoking either.
func launchers(src, receipt string) bool {
	var r struct {
		Tool struct {
			Entrypoints []struct {
				Name string
				Path string `toml:"install-path"`
			}
		}
	}
	data, err := os.ReadFile(receipt)
	if err != nil || toml.Unmarshal(data, &r) != nil || len(r.Tool.Entrypoints) == 0 {
		return false
	}
	for _, entry := range r.Tool.Entrypoints {
		if !fs.ValidPath(entry.Name) || filepath.Base(entry.Name) != entry.Name || filepath.Base(entry.Path) != entry.Name {
			return false
		}
		path := entry.Path
		if !filepath.IsAbs(path) {
			if !filepath.IsLocal(path) {
				return false
			}
			path = filepath.Join(filepath.Dir(filepath.Dir(src)), path)
		}
		if !executable(filepath.Join(src, "bin", entry.Name)) || !executable(path) {
			return false
		}
	}
	return true
}
