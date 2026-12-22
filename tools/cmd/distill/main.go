// Command distill manages isolated provider attempts and verifies them offline or against real tools.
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
	"github.com/pascalandy/nicely/tools/cmd/distill/status"
)

const usage = "usage: just distill start <tool> --workspace <absolute-path> --input <folder> [--mode new|extend|refresh] [--jobs all|<scope>] [--attempt <id>] [--selection-sha256 <digest>] [--grants <file>] | start <tool> --mode restart --workspace <absolute-path> | status <tool> [--workspace <absolute-path>] | verify --offline <tool|--all> | verify <tool> --workspace <absolute-path> [--run <test-filter>]"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func isHelpFlag(arg string) bool {
	return arg == "--help" || arg == "-h" || arg == "help"
}

func run(args []string, out, stderr io.Writer) int {
	if len(args) >= 1 && isHelpFlag(args[0]) {
		_, _ = fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) < 2 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "start":
		if isHelpFlag(args[1]) {
			_, _ = fmt.Fprintln(out, usage)
			return 0
		}
		return runStart(args[1], args[2:], out, stderr)
	case "status":
		if isHelpFlag(args[1]) {
			_, _ = fmt.Fprintln(out, usage)
			return 0
		}
		return runStatus(args[1], args[2:], out, stderr)
	case "verify":
		if isHelpFlag(args[1]) {
			_, _ = fmt.Fprintln(out, usage)
			return 0
		}
		return runVerify(args[1:], out, stderr)
	default:
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
}

func runStart(tool string, args []string, out, stderr io.Writer) int {
	var options InitOptions
	flags := flag.NewFlagSet("start", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&options.Mode, "mode", "new", "new, restart, extend, or refresh")
	flags.StringVar(&options.ID, "attempt", "", "named attempt (defaults to workspace basename)")
	flags.StringVar(&options.Workspace, "workspace", "", "absolute owned workspace ending in the attempt ID")
	flags.StringVar(&options.Input, "input", "", "inventory and selection folder")
	flags.StringVar(&options.Jobs, "jobs", "", "requested scope (defaults to all for new attempts)")
	flags.StringVar(&options.SelectionSHA256, "selection-sha256", "", "optional pinned selection digest")
	repo := flags.String("repo", "..", "source checkout (read only)")
	grants := flags.String("grants", "", "JSON file with explicit grants; creation only")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		return 2
	}
	if options.Mode == "new" && options.Jobs == "" && options.SelectionSHA256 == "" {
		options.Jobs = "all"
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

func runStatus(tool string, args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("workspace", "", "saved attempt workspace")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		return 2
	}
	failure := func(err error) int {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if *dir == "" {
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
	a, b, p, err := loadWorkspace(tool, *dir, true)
	if err != nil {
		return failure(err)
	}
	s := status.Scope{Inventory: a.Inventory, Selection: a.Selection, Frozen: a.Frozen, Grants: a.Record.Grants, Workspace: a.Workspace, Binding: b, Plan: p}
	if err := s.Write(filepath.Join(*dir, "records"), out); err != nil {
		return failure(err)
	}
	return 0
}

type verifyVerdict struct {
	Ready  bool         `json:"ready"`
	Reason string       `json:"reason,omitempty"`
	Next   string       `json:"next,omitempty"`
	Report *live.Report `json:"report,omitempty"`
}

func runVerify(args []string, out, stderr io.Writer) int {
	offline := false
	var rest []string
	for _, arg := range args {
		if arg == "--offline" || arg == "-offline" {
			offline = true
			continue
		}
		rest = append(rest, arg)
	}
	if offline {
		if len(rest) != 1 {
			_, _ = fmt.Fprintln(stderr, usage)
			return 2
		}
		return runOfflineVerify(rest[0], out, stderr)
	}
	if len(rest) < 1 || strings.HasPrefix(rest[0], "-") {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	tool := rest[0]
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("workspace", "", "saved attempt workspace")
	filter := flags.String("run", "", "optional uncached Go test filter (partial run)")
	if err := flags.Parse(rest[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	if flags.NArg() != 0 || *dir == "" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	fail := func(err error, report *live.Report) int {
		_ = json.NewEncoder(out).Encode(verifyVerdict{
			Ready:  false,
			Reason: err.Error(),
			Next:   "Correct the reported prerequisite and repeat verify.",
			Report: report,
		})
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	a, b, p, err := loadWorkspace(tool, *dir, false)
	if err != nil {
		return fail(err, nil)
	}
	if err := a.CheckAction(access.Request{Action: access.Scratch, Target: "target"}); err != nil {
		return fail(err, nil)
	}
	if *filter != "" {
		p.Filter = *filter
	}
	if prev, had := os.LookupEnv("NCLY_DISTILL_LIVE"); !had || prev != "1" {
		if err := os.Setenv("NCLY_DISTILL_LIVE", "1"); err != nil {
			return fail(err, nil)
		}
		defer func() {
			if had {
				_ = os.Setenv("NCLY_DISTILL_LIVE", prev)
			} else {
				_ = os.Unsetenv("NCLY_DISTILL_LIVE")
			}
		}()
	}
	report, execErr := finish.Execute(context.Background(), a.Workspace, b, p)
	if execErr != nil {
		return fail(execErr, &report)
	}
	if *filter != "" {
		return fail(fmt.Errorf("filtered verification is partial; rerun verify without --run for ready"), &report)
	}
	if err := finish.Check(a.Workspace, b, p, a.Frozen); err != nil {
		return fail(err, &report)
	}
	if err := json.NewEncoder(out).Encode(verifyVerdict{Ready: true, Report: &report}); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func runOfflineVerify(target string, out, stderr io.Writer) int {
	reports, err := checkProviders(filepath.Join("..", "providers"), target)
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
