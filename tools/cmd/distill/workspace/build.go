package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Build uses prepared source with vendored dependencies and sidecar paths relative to bin.
type Build struct {
	Go, Source, Package, Name, Revision string
	Sidecars                            map[string][]byte
}

type Receipt struct {
	Attempt, Nonce, Revision, Executable, SHA256 string
	Core, CoreSHA256                             string
	Sidecars                                     map[string]string
}

func (w *Workspace) Build(ctx context.Context, b Build) error {
	if err := w.check(false); err != nil {
		return err
	}
	if !filepath.IsAbs(b.Go) || !filepath.IsAbs(b.Source) || !strings.HasPrefix(b.Package, "./") || !fs.ValidPath(b.Package[2:]) ||
		!strings.HasPrefix(b.Name, "ncly-") || !records.IsID(b.Name) || strings.TrimSpace(b.Revision) == "" || len(b.Sidecars[b.Name+".toml"]) == 0 {
		return fmt.Errorf("invalid provider build inputs")
	}
	receipt := filepath.Join(w.Dir(), "build.json")
	if err := os.Remove(receipt); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	stage, err := os.MkdirTemp(w.Dir(), ".build-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	for name, data := range b.Sidecars {
		allowed := name == b.Name+".toml" || strings.HasPrefix(name, b.Name+".locales/") || strings.HasPrefix(name, b.Name+".skill/")
		if !fs.ValidPath(name) || !allowed {
			return fmt.Errorf("invalid sidecar path %s", name)
		}
		path := filepath.Join(stage, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, b.Go, "build", "-buildvcs=false", "-mod=vendor", "-o", filepath.Join(stage, b.Name), b.Package)
	cmd.Dir, cmd.Env = b.Source, w.Environment()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build provider: %w: %s", err, out)
	}
	bin := filepath.Join(w.Dir(), "bin")
	record, err := w.fingerprint(stage, b.Name, b.Revision)
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "build.json"), data, 0o600); err != nil {
		return err
	}
	if err := w.check(false); err != nil {
		return err
	}
	if err := os.RemoveAll(bin); err != nil {
		return err
	}
	if err := os.Rename(stage, bin); err != nil {
		return err
	}
	return os.Rename(filepath.Join(bin, "build.json"), receipt)
}

func artifactHash(path string, executable bool) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || executable && info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("invalid artifact at %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func (w *Workspace) fingerprint(dir, name, revision string) (Receipt, error) {
	bin := filepath.Join(w.Dir(), "bin")
	r := Receipt{Attempt: w.saved.ID, Nonce: w.saved.Nonce, Revision: revision, Executable: filepath.Join(bin, name), Sidecars: map[string]string{}}
	core := filepath.Join(w.Dir(), "core", "ncly")
	if hash, err := artifactHash(core, true); err == nil {
		r.Core, r.CoreSHA256 = core, hash
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Receipt{}, err
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		executable := path == filepath.Join(dir, name)
		digest, err := artifactHash(path, executable)
		if err != nil {
			return err
		}
		if executable {
			r.SHA256 = digest
		} else {
			r.Sidecars[filepath.Join(bin, strings.TrimPrefix(path, dir))] = digest
		}
		return nil
	})
	return r, err
}

func (w *Workspace) Verified() (Receipt, error) {
	if err := w.check(false); err != nil {
		return Receipt{}, err
	}
	var saved Receipt
	if err := readRecord(filepath.Join(w.Dir(), "build.json"), &saved); err != nil {
		return Receipt{}, err
	}
	current, err := w.fingerprint(filepath.Join(w.Dir(), "bin"), filepath.Base(saved.Executable), saved.Revision)
	if err != nil {
		return Receipt{}, err
	}
	if saved.Attempt != current.Attempt || saved.Nonce != current.Nonce || saved.Revision == "" ||
		saved.Core != current.Core || saved.CoreSHA256 != current.CoreSHA256 ||
		saved.Executable != current.Executable || saved.SHA256 == "" || saved.SHA256 != current.SHA256 ||
		saved.Sidecars[saved.Executable+".toml"] == "" || !maps.Equal(saved.Sidecars, current.Sidecars) {
		return Receipt{}, fmt.Errorf("unverified provider build in %s", w.Dir())
	}
	return current, nil
}

func (w *Workspace) Command(ctx context.Context, args ...string) (*exec.Cmd, error) {
	r, err := w.Verified()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, r.Executable, args...)
	cmd.Dir, cmd.Env = w.Target(), w.Environment()
	return cmd, nil
}
