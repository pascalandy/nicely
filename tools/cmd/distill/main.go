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
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
	"github.com/pascalandy/nicely/tools/cmd/distill/finish"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/review"
	"github.com/pascalandy/nicely/tools/cmd/distill/status"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, stderr io.Writer) int {
	if len(args) >= 2 && args[0] == "review" {
		return runReview(args[1], args[2:], out, stderr)
	}
	if len(args) >= 2 && (args[0] == "live" || args[0] == "finish" || args[0] == "status") {
		return runLive(args[0], args[1], args[2:], out, stderr)
	}
	if len(args) >= 2 && args[0] == "init" {
		return runInit(args[1], args[2:], out, stderr)
	}
	if len(args) != 2 || args[0] != "check" {
		_, _ = fmt.Fprintln(stderr, "usage: just distill check <tool|--all> | status <tool> [--workspace <absolute-path>] | finish <tool> --workspace <absolute-path> | review <tool> --workspace <absolute-path> [--event <json-file>] | live <tool> --workspace <absolute-path> [--run <test-filter>] | init <tool> --mode <new|restart|extend|refresh> --attempt <id> --workspace <absolute-path> [--input <folder> (--selection-sha256 <approved-digest> | --request <coordinator-file>)]")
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

func runLive(mode, tool string, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("workspace", "", "saved attempt workspace")
	var filter string
	if mode == "live" {
		flags.StringVar(&filter, "run", "", "uncached Go test filter")
	}
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	failure := func(err error) int {
		if mode == "finish" {
			_ = json.NewEncoder(out).Encode(map[string]any{"ready": false, "reason": err.Error(), "next": "Correct the reported prerequisite and repeat finish."})
		}
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if mode == "status" && *dir == "" {
		for _, path := range []string{".", ".."} {
			if _, err := os.Lstat(filepath.Join(path, attemptFile)); !errors.Is(err, os.ErrNotExist) {
				absolute, err := filepath.Abs(path)
				if err != nil {
					return failure(err)
				}
				*dir = absolute
				break
			}
		}
		if *dir == "" {
			if err := providerStatus(tool, out); err != nil {
				return failure(err)
			}
			return 0
		}
	}
	a, err := LoadAttempt(*dir, tool)
	if err == nil && mode == "live" {
		err = a.CheckAction(access.Request{Action: access.Scratch, Target: "target"})
	}
	var p live.Plan
	settings := false
	if err == nil {
		err = readJSONFile(filepath.Join(a.Workspace.Dir(), "live.json"), &p)
		settings = err == nil
		if mode == "status" && errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		return failure(err)
	}
	if filter != "" {
		p.Filter = filter
	}
	b := live.Binding{Attempt: a.Record.ID, SelectionSHA256: a.Record.SelectionSHA256, Tool: a.Record.Tool, Executable: a.Record.Executable, Version: a.Inventory.Tool.Version}
	b.Coverage = a.Inventory.Coverage
	b.Repository, err = filepath.Abs("..")
	if err == nil {
		b.Repository, err = filepath.EvalSymlinks(b.Repository)
	}
	// The workspace holds the run settings. The tested revision holds what each assertion proves.
	if err == nil && settings {
		err = live.PinnedPlan(context.Background(), b.Repository, b.Tool, &p)
		if mode == "status" && err != nil {
			p.Cases, p.Fixtures, err = nil, nil, nil
		}
	}
	if err != nil {
		return failure(err)
	}
	b.Required, err = live.Required(a.Inventory.Coverage, a.Frozen.Expected(0))
	if err != nil {
		return failure(err)
	}
	p.Cases = live.Scoped(p.Cases, b.Required)
	if mode == "status" {
		s := status.Scope{Inventory: a.Inventory, Selection: a.Selection, Frozen: a.Frozen, Grants: a.Record.Grants, Workspace: a.Workspace, Binding: b, Plan: p}
		if err := s.Write(filepath.Join(*dir, "records"), out); err != nil {
			return failure(err)
		}
		return 0
	}
	if mode == "finish" {
		if err := finish.Check(a.Workspace, b, p, a.Frozen); err != nil {
			return failure(err)
		}
		if err := json.NewEncoder(out).Encode(map[string]bool{"ready": true}); err != nil {
			return failure(err)
		}
		return 0
	}
	report, err := finish.Execute(context.Background(), a.Workspace, b, p)
	err = errors.Join(err, json.NewEncoder(out).Encode(report))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func providerStatus(tool string, out io.Writer) error {
	if !records.IsID(tool) {
		return fmt.Errorf("specify a public provider name")
	}
	dir := filepath.Join("..", "providers", tool)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("no distillation records for %q", tool)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	pin, err := root.ReadFile("selection.sha256")
	if err != nil {
		return fmt.Errorf("selection.sha256: restore the approved selection or specify --workspace")
	}
	var s status.Scope
	s.Inventory, s.Selection, s.Frozen, err = readScope(root.FS(), strings.TrimSpace(string(pin)))
	if err != nil {
		return err
	}
	if s.Inventory.Tool.PublicName != tool {
		return fmt.Errorf("inventory.toml: restore the public_name for %s", tool)
	}
	return s.Write(dir, out)
}

func runInit(tool string, args []string, out, stderr io.Writer) int {
	var options InitOptions
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&options.Mode, "mode", "", "new, restart, extend, or refresh")
	flags.StringVar(&options.ID, "attempt", "", "named attempt")
	flags.StringVar(&options.Workspace, "workspace", "", "absolute owned workspace ending in the attempt ID")
	flags.StringVar(&options.Input, "input", "", "inventory and proposed selection folder")
	flags.StringVar(&options.Request, "request", "", "independent coordinator match for a new request")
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
