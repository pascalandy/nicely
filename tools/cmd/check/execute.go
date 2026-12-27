package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

func child(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Env = dir, append(cleanEnv(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err
		}
		return nil
	}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func command(ctx context.Context, dir string, env []string, args ...string) error {
	cmd := child(ctx, dir, env, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func recipe(ctx context.Context, root string, args ...string) error {
	prefix := []string{"just", "--justfile", filepath.Join(root, "justfile"), "--working-directory", root}
	return command(ctx, root, nil, append(prefix, args...)...)
}

func execute(ctx context.Context, o options, p plan) error {
	if p.Tier == "full" {
		start := time.Now()
		var err error
		if o.phase == "code" && !o.full {
			err = fullCode(ctx, o, p)
		} else if o.phase == "test" && !o.full {
			err = recipe(ctx, o.root, "test")
		} else {
			var securityErr error
			// The part code holds the security scan, so the parts together run it once.
			if o.part == "" || o.part == "code" {
				securityStart := time.Now()
				securityErr = security(ctx, o.root, p)
				timing("security", securityStart, securityErr)
				if securityErr != nil && !o.keep {
					return securityErr
				}
			}
			args := []string{"bash", filepath.Join(o.root, "scripts/check.sh"), "--base", p.Base}
			if o.keep {
				args = append(args, "--keep-going")
			}
			if o.part != "" {
				args = append(args, "--part", o.part)
			}
			err = errors.Join(securityErr, command(ctx, o.root, nil, args...))
		}
		timing("full", start, err)
		return err
	}
	phases := []string{"build", "format", "lint", "vet", "tidy"}
	if o.phase == "all" {
		phases = append(phases, "test")
	}
	phases = append(phases, "security", "limits")
	if o.phase == "test" {
		phases = []string{"test"}
	}
	var toolchain, vettool string
	needsCode, needsVet := false, false
	for _, target := range p.Targets {
		needsCode = needsCode || !target.TestsOnly
		needsVet = needsVet || !target.TestsOnly && target.Module != "tools"
	}
	if needsCode && o.phase != "test" {
		data, err := output(ctx, repositoryPath(o.root, "tools"), "go", "env", "GOVERSION")
		if err != nil {
			return err
		}
		toolchain = strings.TrimSpace(string(data))
		if needsVet {
			data, err = output(ctx, o.root, "go", "tool", "-n", "nicelyvet")
			if err != nil {
				return err
			}
			vettool = strings.TrimSpace(string(data))
		}
	}
	// Only the whole check runs the race detector and the template test. The hooks run --phase code and test.
	whole := o.phase == "all"
	runPhase := func(phase string) error {
		start := time.Now()
		var err error
		switch phase {
		case "security":
			err = security(ctx, o.root, p)
		case "limits":
			err = recipe(ctx, o.root, "limits", "--base", p.Base)
		case "test-shell", "template":
			err = recipe(ctx, o.root, phase)
		case "test":
			err = testPhase(ctx, o, p, whole)
		default:
			err = packagePhase(ctx, o, p, phase, toolchain, vettool)
		}
		timing(phase, start, err)
		return err
	}
	// These two build and start programs for minutes, so each runs alone, after the others.
	last := []string{}
	if whole && p.Shared {
		last = append(last, "test-shell", "template")
	}
	if o.jobs == 1 {
		phases = append(phases, last...)
		var failures []error
		for _, phase := range phases {
			err := runPhase(phase)
			if err != nil {
				if !o.keep {
					return err
				}
				failures = append(failures, fmt.Errorf("%s: %w", phase, err))
			}
			if ctx.Err() != nil {
				break
			}
		}
		return errors.Join(failures...)
	}
	var wg sync.WaitGroup
	results := make([]error, len(phases))
	slots := make(chan struct{}, o.jobs)
	for i, phase := range phases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = runPhase(phase)
		}()
	}
	wg.Wait()
	for _, phase := range last {
		if ctx.Err() != nil {
			results = append(results, fmt.Errorf("%s: %w", phase, ctx.Err()))
			break
		}
		results = append(results, runPhase(phase))
	}
	return errors.Join(results...)
}

func packagePhase(ctx context.Context, o options, p plan, phase, toolchain, vettool string) error {
	root := o.root
	var failures []error
	// fail keeps an error, and says whether the phase must stop.
	fail := func(err error) bool {
		failures = append(failures, err)
		return !o.keep || ctx.Err() != nil
	}
	for _, m := range modules() {
		var selected []string
		var formatFiles []string
		for _, target := range p.Targets {
			if target.Module == m.dir && (!target.TestsOnly || phase == "tidy") {
				pattern := target.Package
				if phase == "lint" {
					rel, err := filepath.Rel(repositoryPath(root, m.dir), repositoryPath(root, target.Dir))
					if err != nil {
						return err
					}
					pattern = "./" + filepath.ToSlash(rel)
				}
				selected = append(selected, pattern)
				if phase == "format" {
					dir := repositoryPath(root, target.Dir)
					entries, err := os.ReadDir(dir)
					if err != nil {
						return err
					}
					for _, entry := range entries {
						if strings.HasSuffix(entry.Name(), ".go") && !strings.HasPrefix(entry.Name(), ".") {
							if !entry.Type().IsRegular() {
								return fmt.Errorf("irregular Go formatter input in %q", target.Dir)
							}
							formatFiles = append(formatFiles, filepath.Join(dir, entry.Name()))
						}
					}
				}
			}
		}
		if len(selected) == 0 || (phase == "vet" && m.dir == "tools") {
			continue
		}
		dir := repositoryPath(root, m.dir)
		var args, env []string
		switch phase {
		case "tidy":
			args = []string{"go", "mod", "tidy", "-diff"}
			selected = nil
		case "build":
			args = []string{"go", "build", "-o", os.DevNull}
		case "format", "lint":
			args = []string{"go", "tool", "-modfile=" + filepath.Join(root, "tools/go.mod"), "golangci-lint"}
			env = []string{"GOTOOLCHAIN=" + toolchain}
			if phase == "format" {
				args = append(args, "fmt", "--diff")
				// golangci fmt accepts filesystem paths, while run accepts package patterns.
				selected = formatFiles
			} else {
				args = append(args, "run")
			}
		case "vet":
			args = []string{"go", "vet", "-vettool=" + vettool}
		default:
			return fmt.Errorf("unknown phase %q", phase)
		}
		if err := command(ctx, dir, env, append(args, selected...)...); err != nil && fail(err) {
			return errors.Join(failures...)
		}
	}
	if phase == "vet" {
		for goos, names := range p.Foreign {
			if err := command(ctx, root, []string{"GOOS=" + goos, "CGO_ENABLED=0"}, append([]string{"go", "vet"}, names...)...); err != nil && fail(fmt.Errorf("the files for %s: %w", goos, err)) {
				return errors.Join(failures...)
			}
		}
	}
	return errors.Join(failures...)
}

// testPhase runs the selected tests in batches. race runs the marked packages under the race detector.
func testPhase(ctx context.Context, o options, p plan, race bool) error {
	var failures []error
	for _, m := range modules() {
		// The parallel cases of sdk/providertest load every core, and the pty scenarios of
		// cmd/ncly time out beside them. So that package runs alone, after the others.
		batches := []struct {
			flags    []string
			packages []string
		}{{}, {flags: []string{"-count=1"}}, {flags: []string{"-race"}}, {flags: []string{"-race", "-count=1"}}, {}}
		for _, target := range p.Targets {
			if target.Module != m.dir {
				continue
			}
			i := 0
			if target.Fresh {
				i = 1
			}
			if race && target.Race {
				i += 2
			}
			if target.Dir == "sdk/providertest" {
				batches[4].flags = batches[i].flags
				i = 4
			}
			batches[i].packages = append(batches[i].packages, target.Package)
		}
		for _, batch := range batches {
			if len(batch.packages) == 0 {
				continue
			}
			args := append(append([]string{"go", "test"}, batch.flags...), batch.packages...)
			if err := command(ctx, repositoryPath(o.root, m.dir), nil, args...); err != nil {
				// A red batch never hides the result of the next one.
				failures = append(failures, err)
				if !o.keep || ctx.Err() != nil {
					return errors.Join(failures...)
				}
			}
		}
	}
	return errors.Join(failures...)
}
