// Command toolgraph checks and shows the tool graph of D079, docs/tool-graph/graph.toml.
// It names each broken key, or counts the tools by status, by kind, and by install chain.
// With a tool name, it prints the install chain of that tool on each platform, one tool per line.
// It reads the one file and writes nothing.
// TestRepositoryToolGraph runs the same check on this repository for `just test`.
//
// It also compares the GitHub issues of the graph with the bodies that the graph renders.
// It changes an issue only with --write, and --diff prints the lines that differ.
//
// toolgraph show <repository root> [<tool>]
// toolgraph issues <repository root> [--write] [--diff]
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = "usage: toolgraph show <repository root> [<tool>]\n       toolgraph issues <repository root> [--write] [--diff]"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "toolgraph:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) >= 2 && args[0] == "issues" {
		sync := issueSync{root: args[1], gh: runGH, out: out}
		for _, flag := range args[2:] {
			switch flag {
			case "--write":
				sync.write = true
			case "--diff":
				sync.diff = true
			default:
				return errors.New(usage)
			}
		}
		return sync.run()
	}
	if len(args) < 2 || len(args) > 3 || args[0] != "show" {
		return errors.New(usage)
	}
	g, problems, err := loadGraph(os.DirFS(args[1]))
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		if _, err := io.WriteString(out, strings.Join(problems, "\n")+"\n"); err != nil {
			return err
		}
		return fmt.Errorf("%d problems in %s; fix them as each line says", len(problems), graphFile)
	}
	text := g.summary()
	if len(args) == 3 {
		t := g.tool(args[2])
		if t == nil {
			return fmt.Errorf("%s holds no table [tool.%s]", graphFile, args[2])
		}
		text = g.describe(*t)
	}
	_, err = io.WriteString(out, text)
	return err
}
