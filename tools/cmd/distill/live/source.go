package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func sourceRevision(ctx context.Context, repo string) (string, error) {
	real, err := filepath.EvalSymlinks(repo)
	if err != nil || real != repo || !filepath.IsAbs(repo) {
		return "", fmt.Errorf("live requires a canonical local repository")
	}
	cmd := gitRead(ctx, repo, "rev-parse", "--show-toplevel", "HEAD")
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
func snapshot(ctx context.Context, repo, dst, tool string, build workspace.Build) (resultErr error) {
	if build.Source != "" || len(build.Sidecars) != 0 {
		return fmt.Errorf("omit prepared source and sidecars")
	}
	revision, err := sourceRevision(ctx, repo)
	if err != nil {
		return err
	}
	if !records.IsID(tool) || revision != build.Revision || build.Name != "ncly-"+tool || build.Package != "./providers/"+tool+"/cmd/ncly-"+tool {
		return fmt.Errorf("expected the pinned HEAD and provider package")
	}
	info, err := os.Lstat(dst)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("expected a fresh source directory")
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, root.Close()) }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil || len(entries) != 0 {
		return fmt.Errorf("source stage must be empty")
	}

	// Read Git blobs directly. Archive attributes can omit or rewrite tracked files.
	tree, err := gitRead(ctx, repo, "ls-tree", "-rz", revision).Output()
	if err != nil {
		return err
	}
	var names, ids []string
	for entry := range strings.SplitSeq(string(tree), "\x00") {
		if entry == "" {
			continue
		}
		fields, name, ok := strings.Cut(entry, "\t")
		parts := strings.Fields(fields)
		if !ok || len(parts) != 3 || parts[1] != "blob" || (parts[0] != "100644" && parts[0] != "100755") || !fs.ValidPath(name) {
			return fmt.Errorf("unsupported pinned source entry")
		}
		names = append(names, filepath.FromSlash(name))
		ids = append(ids, parts[2])
	}
	if len(names) == 0 {
		return fmt.Errorf("empty source tree")
	}
	batch := gitRead(ctx, repo, "cat-file", "--batch")
	batch.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
	raw, err := batch.Output()
	if err != nil {
		return err
	}
	for i, name := range names {
		header, rest, ok := bytes.Cut(raw, []byte{'\n'})
		size, match := strings.CutPrefix(string(header), ids[i]+" blob ")
		n, err := strconv.Atoi(size)
		if !ok || !match || err != nil || n < 0 || n >= len(rest) || rest[n] != '\n' {
			return fmt.Errorf("invalid pinned source blob")
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		if err := root.WriteFile(name, rest[:n], 0o600); err != nil {
			return err
		}
		raw = rest[n+1:]
	}
	return nil
}

func gitRead(ctx context.Context, repo string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "-C", repo}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1"}
	return cmd
}
