// Command catalogs checks and updates Nicely translation catalogs.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	root, cwd, rest, err := parseFlags(args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	if root == "" {
		root, err = findRepoRoot(cwd)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if len(rest) == 0 {
		printUsage(stderr)
		return 2
	}
	switch rest[0] {
	case "release":
		if len(rest) != 1 {
			_, _ = fmt.Fprintln(stderr, "usage: catalogs release")
			return 2
		}
		return runRelease(root, stdout, stderr)
	case "todo":
		if len(rest) < 2 {
			_, _ = fmt.Fprintln(stderr, "usage: catalogs todo <lang> [<owner>...]")
			return 2
		}
		return runTodo(root, rest[1], rest[2:], stdout, stderr)
	case "apply":
		if len(rest) != 4 {
			_, _ = fmt.Fprintln(stderr, "usage: catalogs apply <lang> <owner> <file>")
			return 2
		}
		return runApply(root, cwd, rest[1], rest[2], rest[3], stdout, stderr)
	case "exceptions":
		if len(rest) != 1 {
			_, _ = fmt.Fprintln(stderr, "usage: catalogs exceptions")
			return 2
		}
		return runExceptions(root, stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "unknown subcommand %q\n", rest[0])
		printUsage(stderr)
		return 2
	}
}

func parseFlags(args []string) (root, cwd string, rest []string, err error) {
	cwd, _ = os.Getwd()
	for len(args) > 0 {
		switch {
		case args[0] == "--root":
			if len(args) < 2 {
				return "", "", nil, fmt.Errorf("--root needs a value")
			}
			root, args = args[1], args[2:]
		case strings.HasPrefix(args[0], "--root="):
			root, args = strings.TrimPrefix(args[0], "--root="), args[1:]
		case args[0] == "--cwd":
			if len(args) < 2 {
				return "", "", nil, fmt.Errorf("--cwd needs a value")
			}
			cwd, args = args[1], args[2:]
		case strings.HasPrefix(args[0], "--cwd="):
			cwd, args = strings.TrimPrefix(args[0], "--cwd="), args[1:]
		case args[0] == "--":
			return root, cwd, args[1:], nil
		default:
			return root, cwd, args, nil
		}
	}
	return root, cwd, nil, nil
}

func findRepoRoot(start string) (string, error) {
	dir := start
	for {
		core := filepath.Join(dir, "internal", "cli", "locales", "en.toml")
		sdk := filepath.Join(dir, "sdk", "i18n", "locales", "en.toml")
		if fileExists(core) && fileExists(sdk) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("cannot locate Nicely repository root from %s", start)
		}
		dir = parent
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "usage: catalogs [--root <dir>] [--cwd <dir>] <command> [args]")
	_, _ = fmt.Fprintln(w, "commands:")
	_, _ = fmt.Fprintln(w, "  release                     check translation completeness and freshness")
	_, _ = fmt.Fprintln(w, "  todo <lang> [<owner>...]    print missing or stale entries as TOML")
	_, _ = fmt.Fprintln(w, "  apply <lang> <owner> <file> merge translated entries and stamp hashes")
	_, _ = fmt.Fprintln(w, "  exceptions                  list entries exempted from the English rule")
}
