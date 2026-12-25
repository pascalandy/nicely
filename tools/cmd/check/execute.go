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
	phases := []string{"build", "format", "lint", "vet", "test", "security", "limits"}
	switch o.phase {
	case "code":
		phases = []string{"build", "format", "lint", "vet", "security", "limits"}
	case "test":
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
	runPhase := func(phase string) error {
		start := time.Now()
		var err error
		switch phase {
		case "security":
			err = security(ctx, o.root, p)
		case "limits":
			err = recipe(ctx, o.root, "limits", "--base", p.Base)
		default:
			err = packagePhase(ctx, o, p, phase, toolchain, vettool)
		}
		timing(phase, start, err)
		return err
	}
	if o.jobs == 1 {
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
	return errors.Join(results...)
}

func packagePhase(ctx context.Context, o options, p plan, phase, toolchain, vettool string) error {
	root := o.root
	var failures []error
	for _, m := range modules() {
		var selected []string
		var formatFiles []string
		for _, target := range p.Targets {
			if target.Module == m.dir && (phase == "test" || !target.TestsOnly) {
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
		if phase == "test" {
			// The parallel cases of sdk/providertest load every core, and the pty scenarios of
			// cmd/ncly time out beside them. So that package runs alone, after the others.
			batches := make([][]string, 3)
			for _, target := range p.Targets {
				switch {
				case target.Module != m.dir:
				case target.Dir == "sdk/providertest":
					batches[2] = append(batches[2], target.Package)
				case target.Fresh:
					batches[1] = append(batches[1], target.Package)
				default:
					batches[0] = append(batches[0], target.Package)
				}
			}
			for i, batch := range batches {
				if len(batch) == 0 {
					continue
				}
				args := []string{"go", "test"}
				if i > 0 {
					args = append(args, "-count=1")
				}
				if err := command(ctx, dir, nil, append(args, batch...)...); err != nil {
					// A red batch never hides the result of the next one.
					failures = append(failures, err)
					if !o.keep || ctx.Err() != nil {
						return errors.Join(failures...)
					}
				}
			}
			continue
		}
		var args, env []string
		switch phase {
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
		err := command(ctx, dir, env, append(args, selected...)...)
		if err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
