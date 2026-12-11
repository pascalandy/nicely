package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type changes struct {
	Base, Head string
	Paths      []string
}

func cleanEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		// Match Git's repository-local variables, preserving network and user configuration.
		if slices.Contains([]string{
			"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
			"GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE",
			"GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX", "GIT_COMMON_DIR",
			"GIT_INTERNAL_SUPER_PREFIX", "GIT_SHALLOW_FILE",
		}, name) {
			continue
		}
		env = append(env, entry)
	}
	return env
}

func output(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := child(ctx, dir, nil, args...)
	data, err := cmd.Output()
	if err != nil {
		// Child diagnostics can contain changed source. Keep discovery errors free of file contents.
		return nil, fmt.Errorf("%s discovery in %s: %w", args[0], dir, err)
	}
	return data, nil
}

func git(ctx context.Context, root string, args ...string) ([]byte, error) {
	return output(ctx, root, append([]string{"git"}, args...)...)
}

func commit(ctx context.Context, root, ref string) (string, error) {
	data, err := git(ctx, root, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	return strings.TrimSpace(string(data)), err
}

func safePath(name string) bool {
	return name != "" && name != "." && path.Clean(name) == name && !path.IsAbs(name) &&
		name != ".." && !strings.HasPrefix(name, "../") && !strings.Contains(name, "\x00")
}

func discover(ctx context.Context, root, base, expected string) (changes, error) {
	var c changes
	var err error
	c.Head, err = commit(ctx, root, "HEAD")
	if err != nil {
		return c, err
	}
	if expected != "" && expected != c.Head {
		return c, fmt.Errorf("HEAD differs from required SHA %s", expected)
	}
	baseSHA, err := commit(ctx, root, base)
	if err != nil {
		return c, fmt.Errorf("resolve base %q: %w", base, err)
	}
	data, err := git(ctx, root, "merge-base", baseSHA, c.Head)
	if err != nil {
		return c, err
	}
	c.Base = strings.TrimSpace(string(data))
	conflicts, err := git(ctx, root, "ls-files", "--unmerged", "-z")
	if err != nil {
		return c, err
	}
	if len(conflicts) != 0 {
		return c, fmt.Errorf("unmerged index")
	}
	seen := map[string]bool{}
	for _, refs := range [][]string{{c.Base, c.Head}, {"--cached"}, {}} {
		args := append([]string{"diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z", "-M"}, refs...)
		data, err = git(ctx, root, append(args, "--")...)
		if err != nil {
			return c, err
		}
		if err := diffPaths(data, seen); err != nil {
			return c, err
		}
	}
	data, err = git(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return c, err
	}
	for _, name := range strings.Split(string(data), "\x00") {
		if name != "" {
			seen[name] = true
		}
	}
	for name := range seen {
		if !safePath(name) {
			return c, fmt.Errorf("unsafe or unsupported Git path %q", name)
		}
		c.Paths = append(c.Paths, name)
	}
	slices.Sort(c.Paths)
	return c, nil
}

func diffPaths(data []byte, seen map[string]bool) error {
	if len(data) == 0 {
		return nil
	}
	fields := strings.Split(string(data), "\x00")
	if fields[len(fields)-1] != "" {
		return fmt.Errorf("git diff lacks NUL terminator")
	}
	fields = fields[:len(fields)-1]
	for len(fields) > 0 {
		status, n := fields[0], 2
		if status == "" || !strings.ContainsRune("AMDRCT", rune(status[0])) {
			return fmt.Errorf("unsupported Git diff status %q", status)
		}
		if status[0] == 'R' || status[0] == 'C' {
			n = 3
		}
		if len(fields) < n {
			return fmt.Errorf("incomplete Git diff record")
		}
		for _, name := range fields[1:n] {
			seen[name] = true
		}
		fields = fields[n:]
	}
	return nil
}

func repositoryPath(root, name string) string {
	return filepath.Join(root, filepath.FromSlash(name))
}
