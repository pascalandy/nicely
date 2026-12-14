// Command distill manages isolated provider attempts and checks their records offline.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/review"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, stderr io.Writer) int {
	if len(args) >= 2 && args[0] == "review" {
		return runReview(args[1], args[2:], out, stderr)
	}
	if len(args) >= 2 && args[0] == "live" {
		return runLive(args[1], args[2:], out, stderr)
	}
	if len(args) >= 2 && args[0] == "init" {
		return runInit(args[1], args[2:], out, stderr)
	}
	if len(args) != 2 || args[0] != "check" {
		_, _ = fmt.Fprintln(stderr, "usage: just distill check <tool|--all> | review <tool> --workspace <absolute-path> [--event <json-file>] | live <tool> --workspace <absolute-path> [--run <test-filter>] | init <tool> --mode <new|restart|extend|refresh> --attempt <id> --workspace <absolute-path> [--input <folder> --selection-sha256 <approved-digest>]")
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

func runLive(tool string, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("live", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("workspace", "", "saved attempt workspace")
	filter := flags.String("run", "", "uncached Go test filter")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	a, err := LoadAttempt(*dir, tool)
	if err == nil {
		err = a.CheckAction(access.Request{Action: access.Scratch, Target: "target"})
	}
	var p live.Plan
	if err == nil {
		err = readJSONFile(filepath.Join(a.Workspace.Dir(), "live.json"), &p)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if *filter != "" {
		p.Filter = *filter
	}
	b := live.Binding{Attempt: a.Record.ID, SelectionSHA256: a.Record.SelectionSHA256, Tool: a.Record.Tool, Executable: a.Record.Executable, Version: a.Inventory.Tool.Version}
	b.Coverage = a.Inventory.Coverage
	b.Repository, err = filepath.Abs("..")
	if err == nil {
		b.Repository, err = filepath.EvalSymlinks(b.Repository)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	b.Required, err = live.Required(a.Inventory.Coverage, a.Frozen.Expected(0))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	report, err := live.Run(context.Background(), a.Workspace, b, p)
	err = errors.Join(err, json.NewEncoder(out).Encode(report))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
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

func runReview(tool string, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("workspace", "", "saved attempt workspace")
	path := flags.String("event", "", "one JSON review or coordinator extension; omit for read-only replay")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	a, err := LoadAttempt(*dir, tool)
	var event *review.Event
	if err == nil && *path != "" {
		event = &review.Event{}
		err = readJSONFile(*path, event)
	}
	var result review.Result
	if err == nil {
		var repo string
		repo, err = filepath.Abs("..")
		if err == nil {
			result, err = review.Check(a.Workspace, review.Binding{Attempt: a.Record.ID, SelectionSHA256: a.Record.SelectionSHA256, Repository: repo}, event)
		}
	}
	if err == nil {
		err = json.NewEncoder(out).Encode(result)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if result.Diagnostic != "" && (event == nil || event.Extension == nil) {
		return 1
	}
	return 0
}
