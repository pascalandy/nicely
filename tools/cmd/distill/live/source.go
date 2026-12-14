package live

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func sourceRevision(ctx context.Context, repo string) (string, error) {
	real, err := filepath.EvalSymlinks(repo)
	if err != nil || real != repo || !filepath.IsAbs(repo) {
		return "", fmt.Errorf("live requires a canonical local repository")
	}
	cmd := exec.CommandContext(ctx, "git", "--no-replace-objects", "-C", repo, "rev-parse", "--show-toplevel", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 || lines[0] != repo || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(lines[1]) {
		return "", fmt.Errorf("invalid checkout HEAD")
	}
	return lines[1], nil
}

// snapshot reads only tracked bytes from the approved checkout commit into a fresh stage.
func snapshot(ctx context.Context, repo, dst string, build workspace.Build) (resultErr error) {
	if build.Source != "" || len(build.Sidecars) != 0 {
		return fmt.Errorf("omit prepared source and sidecars")
	}
	revision, err := sourceRevision(ctx, repo)
	if err != nil {
		return err
	}
	if revision != build.Revision || build.Name != "ncly-qpdf" || build.Package != "./providers/qpdf/cmd/ncly-qpdf" {
		return fmt.Errorf("expected the pinned HEAD and qpdf package")
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, root.Close()) }()
	cmd := exec.CommandContext(ctx, "git", "--no-replace-objects", "-C", repo, "archive", "--format=tar", revision)
	raw, err := cmd.Output()
	if err != nil {
		return err
	}
	reader := tar.NewReader(bytes.NewReader(raw))
	for {
		h, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		// Git stores the commit ID as metadata ahead of the archived files.
		if h.Typeflag == tar.TypeXGlobalHeader {
			if h.PAXRecords["comment"] != revision {
				return fmt.Errorf("archive commit differs from the pinned revision")
			}
			continue
		}
		name := strings.TrimSuffix(h.Name, "/")
		if !fs.ValidPath(name) {
			return fmt.Errorf("unsafe pinned source path")
		}
		path := filepath.FromSlash(name)
		if h.Typeflag == tar.TypeDir {
			if err := root.MkdirAll(path, 0o700); err != nil {
				return err
			}
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return fmt.Errorf("unsupported pinned source entry")
		}
		if err := root.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		if err := root.WriteFile(path, data, 0o600); err != nil {
			return err
		}
	}
}
