package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// readInputs resolves Go's test log relative to the package until the first chdir.
func readInputs(r io.Reader, root, dir string, tracked map[string]bool) (map[string]bool, error) {
	scan := bufio.NewScanner(r)
	line := 1
	if !scan.Scan() || scan.Text() != "# test log" {
		return nil, errors.New("missing Go test log header")
	}
	cwd := repositoryPath(root, dir)
	inputs := map[string]bool{}
	for scan.Scan() {
		line++
		op, name, ok := strings.Cut(scan.Text(), " ")
		if !ok || name == "" {
			return nil, fmt.Errorf("invalid test log line %d", line)
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(cwd, name)
		}
		switch op {
		case "chdir":
			cwd = name
		case "getenv":
			continue
		case "stat", "open":
			rel, err := filepath.Rel(root, name)
			if err != nil {
				return nil, err
			}
			if tracked[rel] && filepath.Dir(rel) != dir {
				inputs[rel] = true
			}
		default:
			return nil, errors.New("unknown test log operation")
		}
	}
	return inputs, scan.Err()
}

func auditReaders(ctx context.Context, root, logs string) error {
	// go list and the test logs name the physical folder, and the checkout can sit behind a link.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	if err := checkModules(ctx, root); err != nil {
		return err
	}
	data, err := git(ctx, root, "ls-files", "-z")
	if err != nil {
		return err
	}
	tracked := map[string]bool{}
	for name := range strings.SplitSeq(string(data), "\x00") {
		if name != "" {
			tracked[name] = true
		}
	}
	if len(tracked) == 0 {
		return errors.New("no tracked inputs")
	}
	readers := map[string][]string{}
	count := 0
	err = filepath.WalkDir(logs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if entry.Name() != "test.log" || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected test log %q", path)
		}
		dir, err := filepath.Rel(logs, filepath.Dir(path))
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		inputs, err := readInputs(f, root, dir, tracked)
		err = errors.Join(err, f.Close())
		if err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		count++
		for name := range inputs {
			readers[name] = append(readers[name], dir)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("no test logs")
	}
	fmt.Fprintf(os.Stderr, "check: %d test logs, %d tracked inputs outside package directories\n", count, len(readers))
	return verifyReaders(readers, newPlanner(ctx, root))
}

func verifyReaders(readers map[string][]string, choose func(changes, bool) (plan, error)) error {
	var missed []error
	for _, name := range slices.Sorted(maps.Keys(readers)) {
		p, err := choose(changes{Paths: []string{name}}, false)
		if err != nil {
			return err
		}
		if p.Tier == "full" {
			continue
		}
		for _, dir := range readers[name] {
			if !slices.ContainsFunc(p.Targets, func(t target) bool { return t.Dir == dir }) {
				missed = append(missed, fmt.Errorf("%s skips reader %s", name, dir))
			}
		}
	}
	return errors.Join(missed...)
}
