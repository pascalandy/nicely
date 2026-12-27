// Command check discovers changed packages and executes their checks, or the exhaustive tier.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

type options struct {
	root, base, head, phase, part, githubOutput string
	planOnly, full, keep                        bool
	jobs                                        int
}

type usageError struct{ error }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "check:", err)
		code := 1
		if _, ok := errors.AsType[usageError](err); ok {
			code = 2
		}
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() > 0 {
			code = exit.ExitCode()
		}
		if ctx.Err() != nil {
			code = 130
		}
		os.Exit(code)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 3 && args[0] == "audit-readers" {
		return auditReaders(ctx, args[1], args[2])
	}
	var o options
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	base := os.Getenv("NCLY_CHECK_BASE")
	if base == "" {
		base = "origin/main"
	}
	flags.StringVar(&o.root, "root", ".", "repository root")
	flags.StringVar(&o.base, "base", base, "merge-base reference; overrides NCLY_CHECK_BASE")
	flags.StringVar(&o.head, "head", "", "require this immutable HEAD SHA")
	flags.StringVar(&o.phase, "phase", "all", "all checks, code without tests, or test only; --full overrides")
	flags.StringVar(&o.githubOutput, "github-output", "", "append tier and integration prerequisites for GitHub Actions")
	flags.BoolVar(&o.planOnly, "plan", false, "print the fresh selection as JSON without executing checks")
	flags.BoolVar(&o.full, "full", false, "select the exhaustive tier")
	flags.StringVar(&o.part, "part", "", "one part of the exhaustive tier, as scripts/check.sh --parts lists them; requires --full")
	flags.BoolVar(&o.keep, "keep-going", false, "run each selected check after failures")
	flags.IntVar(&o.jobs, "jobs", 1, "maximum parallel check phases; more than one requires --keep-going")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return usageError{err}
	}
	if flags.NArg() != 0 || !slices.Contains([]string{"all", "code", "test"}, o.phase) || o.jobs < 1 || (o.jobs > 1 && !o.keep) {
		return usageError{errors.New("use --phase all|code|test and --jobs N with --keep-going for parallel phases")}
	}
	if o.part != "" && !o.full {
		return usageError{errors.New("--part requires --full")}
	}
	root, err := filepath.Abs(o.root)
	if err != nil {
		return err
	}
	o.root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	start := time.Now()
	c, err := discover(ctx, o.root, o.base, o.head)
	timing("discovery", start, err)
	if err != nil {
		return err
	}
	p, err := makePlan(ctx, o.root, c, o.full)
	if err != nil {
		return err
	}
	out := os.Stderr
	if o.planOnly {
		out = os.Stdout
	}
	if err := json.NewEncoder(out).Encode(p); err != nil {
		return err
	}
	if o.githubOutput != "" {
		file, err := os.OpenFile(o.githubOutput, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		// On GitHub, the parts of the full tier run at the same time. For shared code, they end sooner
		// than one job with the race detector, the script tests, and the template test in order.
		_, writeErr := fmt.Fprintf(file, "full=%t\nintegration=%t\n", p.Tier == "full" || p.Shared, p.Integration)
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return err
		}
	}
	if o.planOnly {
		return nil
	}
	return execute(ctx, o, p)
}

func timing(phase string, start time.Time, err error) {
	code := 0
	if err != nil {
		code = 1
		if exited, ok := errors.AsType[*exec.ExitError](err); ok {
			code = exited.ExitCode()
		}
	}
	fmt.Fprintf(os.Stderr, "check phase=%s seconds=%.3f exit=%d\n", phase, time.Since(start).Seconds(), code)
}
