package client

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// CodeOutputConflict reports a concurrent destination change after replace authorization.
const CodeOutputConflict contract.Code = "BEANCOUNT_OUTPUT_CONFLICT"

// Plan describes a checked destination and a single upstream invocation.
type Plan struct {
	Output           platform.FileOutput
	Occupied         bool
	Seed             int64
	program          wrap.Program
	checkDestination func() error
}

// Prepare performs the same path and program checks for execution and preview.
func Prepare(ctx context.Context, c provider.Call, manifest []byte, job string) (Plan, *contract.Outcome) {
	a := c.Args
	path := a[len(a)-1]
	plan := Plan{
		Output: platform.FileOutput{Path: path},
		program: wrap.Program{
			Name:     "bean-" + job,
			Manifest: manifest,
			Input:    path,
			Env:      programEnv(),
			Timeout:  60 * time.Second,
		},
	}
	if job == "format" {
		if platform.CheckRegularInput(a[0]) != nil {
			return Plan{}, failure(c, contract.UsageInvalid, "invalid", "hint", a[0])
		}
		if platform.CheckDistinctPaths(a[0], path) != nil {
			return Plan{}, failure(c, contract.UsageInvalid, "destination", "distinct", path)
		}
		plan.program.Args = []string{platform.FileArg(a[0])}
	} else {
		seed, err := strconv.ParseInt(a[0], 10, 64)
		begin, e1 := time.Parse(time.DateOnly, a[1])
		end, e2 := time.Parse(time.DateOnly, a[2])
		if err != nil || e1 != nil || e2 != nil || !end.After(begin) || begin.Year() == 0 {
			return Plan{}, failure(c, contract.UsageInvalid, "invalid", "hint", path)
		}
		plan.Seed = seed
		plan.program.Args = []string{"--seed", a[0], "--date-begin", a[1], "--date-end", a[2]}
	}
	plan.checkDestination = platform.WatchOutput(path)
	if _, problem := wrap.Check(ctx, c, plan.program); problem != nil {
		return Plan{}, problem
	}
	err := plan.Output.Check()
	plan.Occupied = errors.Is(err, fs.ErrExist)
	if err != nil && !plan.Occupied {
		return Plan{}, failure(c, contract.UsageInvalid, "destination", "distinct", path)
	}
	return plan, nil
}

// Publish streams stdout into private staging and verifies it before publication.
func (p Plan) Publish(ctx context.Context, c provider.Call) (int64, *contract.Outcome) {
	var problem *contract.Outcome
	size, err := p.Output.Publish(func(stage string) error {
		if err := p.checkDestination(); err != nil {
			return err
		}
		e, issue, err := wrap.StreamFile(ctx, c, p.program, stage)
		if err != nil {
			return err
		}
		if issue != nil {
			problem = issue
			return fs.ErrInvalid
		}
		if e.Exit == 0 && len(e.Stderr) > 0 {
			o := e.Malformed()
			problem = &o
			return fs.ErrInvalid
		}
		if e.Exit != 0 {
			o := e.Failed()
			problem = &o
			return fs.ErrInvalid
		}
		return nil
	}, func(r io.Reader) error {
		if p.program.Name == "bean-format" {
			return verifyFormat(c.Args[0], r)
		}
		return verifyExample(r, c.Args[1], c.Args[2])
	})
	if problem != nil {
		return 0, problem
	}
	if errors.Is(err, fs.ErrExist) && c.Flags["force"] == "true" {
		err = platform.ErrOutputChanged
	}
	if errors.Is(err, fs.ErrExist) {
		o := provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(p.Output.Path)})
		return 0, &o
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return 0, failure(c, CodeOutputConflict, "output-conflict", "output-conflict-hint", p.Output.Path)
	}
	if err != nil {
		return 0, failure(c, contract.Runtime, "failed", "retry", p.Output.Path)
	}
	return size, nil
}

func verifyFormat(path string, r io.Reader) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	before, after := bufio.NewReader(f), bufio.NewReader(r)
	for {
		a, ea := before.ReadString('\n')
		b, eb := after.ReadString('\n')
		if ea != nil && !errors.Is(ea, io.EOF) {
			return ea
		}
		if eb != nil && !errors.Is(eb, io.EOF) {
			return eb
		}
		if !utf8.ValidString(b) {
			return fs.ErrInvalid
		}
		if strings.Join(strings.Fields(a), " ") != strings.Join(strings.Fields(b), " ") {
			return fs.ErrInvalid
		}
		if errors.Is(ea, io.EOF) && a != "" && eb == nil {
			_, err := after.ReadByte()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fs.ErrInvalid
		}
		if errors.Is(ea, io.EOF) && errors.Is(eb, io.EOF) {
			return nil
		}
		if ea != nil || eb != nil {
			return io.ErrUnexpectedEOF
		}
	}
}

func verifyExample(r io.Reader, begin, end string) error {
	br := bufio.NewReader(r)
	dates, generated, posting := false, false, false
	last := ""
	for {
		raw, err := br.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if raw != "" {
			if !utf8.ValidString(raw) || !strings.HasSuffix(raw, "\n") {
				return fs.ErrInvalid
			}
			l := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
			if l != "" {
				last = l
			}
			dates = dates || l == ";; Dates: "+begin+" - "+end
			generated = generated || l == ";; THIS FILE HAS BEEN AUTO-GENERATED."
			posting = posting || strings.Contains(l, " * \"")
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	if !dates || !generated || !posting || last != "* Cash" {
		return fs.ErrInvalid
	}
	return nil
}
