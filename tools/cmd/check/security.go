package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func security(ctx context.Context, root string, p plan) (err error) {
	// Hooks scan their index separately, including a temporary index used by git commit --only.
	if p.Base != p.Head {
		if err := command(ctx, root, nil, "gitleaks", "git", "--no-banner", "--redact", "--log-level", "warn",
			"--log-opts="+p.Base+".."+p.Head); err != nil {
			return err
		}
	}
	scratch, err := os.MkdirTemp("", "ncly-affected-security-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(scratch)) }()
	for _, name := range p.Paths {
		if err := copyChanged(root, scratch, name); err != nil {
			return err
		}
	}
	return command(ctx, root, nil, "gitleaks", "dir", "--no-banner", "--redact", "--log-level", "warn",
		"--config", filepath.Join(root, ".gitleaks.toml"), scratch)
}

func copyChanged(root, scratch, name string) (err error) {
	if !safePath(name) {
		return fmt.Errorf("unsafe scan path %q", name)
	}
	source := repositoryPath(root, name)
	info, err := os.Lstat(source)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(source))
	if err != nil {
		return err
	}
	if parent != root && !strings.HasPrefix(parent, root+string(filepath.Separator)) {
		return fmt.Errorf("scan path escapes repository: %q", name)
	}
	dest := repositoryPath(scratch, name)
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		text, err := os.Readlink(source)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, []byte(text), 0o600)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("unsupported scan input %q", name)
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	return errors.Join(copyErr, out.Close())
}
