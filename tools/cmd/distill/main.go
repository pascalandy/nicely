// Command distill manages isolated provider attempts and checks their records offline.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, stderr io.Writer) int {
	if len(args) >= 2 && args[0] == "init" {
		return runInit(args[1], args[2:], out, stderr)
	}
	if len(args) != 2 || args[0] != "check" {
		_, _ = fmt.Fprintln(stderr, "usage: just distill check <tool|--all> | init <tool> --mode <new|restart|extend|refresh> --attempt <id> --workspace <absolute-path> [--input <folder> --selection-sha256 <approved-digest>]")
		return 2
	}
	reports, err := checkProviders(filepath.Join("..", "providers"), args[1])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	failed := false
	enc := json.NewEncoder(out)
	for _, r := range reports {
		if err := enc.Encode(r); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		failed = failed || len(r.Diagnostics) > 0
	}
	if failed {
		return 1
	}
	return 0
}

func runInit(tool string, args []string, out, stderr io.Writer) int {
	var options InitOptions
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&options.Mode, "mode", "", "new, restart, extend, or refresh")
	flags.StringVar(&options.ID, "attempt", "", "named attempt")
	flags.StringVar(&options.Workspace, "workspace", "", "absolute owned workspace ending in the attempt ID")
	flags.StringVar(&options.Input, "input", "", "approved inventory and selection folder")
	flags.StringVar(&options.SelectionSHA256, "selection-sha256", "", "independently approved selection digest")
	repo := flags.String("repo", "..", "source checkout (read only)")
	grants := flags.String("grants", "", "JSON file with independent grants; creation only")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	if *grants != "" {
		options.Grants = &access.Grants{}
		if err := readJSONFile(*grants, options.Grants); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
	}
	a, err := InitAttempt(*repo, tool, options)
	if err == nil {
		err = json.NewEncoder(out).Encode(a.Record)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
