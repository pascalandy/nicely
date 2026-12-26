package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Ran is what a config with programs gave: facts, or a text report.
type Ran struct {
	Programs []Program
	Facts    []Fact
	Text     []byte
}

// Run runs a config with its programs. A dry run only lists them.
func (c Client) Run(ctx context.Context, from Source, text, dryRun bool) (Ran, error) {
	if err := c.check(ctx); err != nil {
		return Ran{}, err
	}
	if len(from.Modules) > 0 || from.Config == "" && from.Preset == "" {
		return Ran{}, Usage("run_source", "")
	}
	s, err := newScratch()
	if err != nil {
		return Ran{}, err
	}
	defer s.remove()
	from.facts = !text
	what, err := c.choose(ctx, s, from)
	if err != nil {
		return Ran{}, err
	}
	out := Ran{Programs: what.programs}
	switch {
	case len(out.Programs) == 0:
		return Ran{}, Usage("no_program", from.Config+from.Preset)
	case dryRun:
		return out, nil
	case text:
		// A second run would start the programs again, so the text itself names each module that found nothing.
		out.Text, err = c.text(ctx, what, Style{ShowErrors: true}, nil, nil)
	default:
		out.Facts, err = c.facts(ctx, what, false)
	}
	return out, err
}

// Created is a new config file, or the plan for it.
type Created struct {
	Modules      []string
	BytesWritten int64
	Overwrite    bool
}

// CreateConfig writes a config that names modules, or the default ones.
func (c Client) CreateConfig(ctx context.Context, path string, modules []string, replace, dryRun bool) (Created, error) {
	if err := c.check(ctx); err != nil {
		return Created{}, err
	}
	var err error
	var args []string
	if len(modules) > 0 {
		modules, err = c.names(ctx, modules)
		args = []string{"--structure", strings.Join(modules, ":")}
	} else {
		modules, err = c.Structure(ctx)
		for i := range modules {
			modules[i] = strings.ToLower(modules[i])
		}
	}
	if err != nil {
		return Created{}, err
	}
	out := platform.FileOutput{Path: path, Replace: replace}
	if err := out.Check(); err != nil {
		return Created{}, outputError(err, path)
	}
	plan := Created{Modules: modules}
	if _, err := os.Lstat(path); err == nil {
		plan.Overwrite = true
	}
	if dryRun {
		return plan, nil
	}
	plan.BytesWritten, err = out.Publish(func(stage string) error {
		program := c.program(append([]string{"--config", noConfig, "--gen-config", "-"}, args...)...)
		ended, problem, err := wrap.StreamFile(ctx, c.Call, program, stage)
		switch {
		case problem != nil:
			return &WrapOutcomeError{Outcome: *problem}
		case err != nil:
			return err
		case ended.Exit != 0:
			return mapStderr(ended.Stderr)
		}
		return nil
	}, func(r io.Reader) error { return checkCreated(r, modules) })
	return plan, outputError(err, path)
}

// checkCreated wants one JSON object that names exactly these modules.
func checkCreated(r io.Reader, modules []string) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var config struct {
		Modules []string `json:"modules"`
	}
	if dec.Decode(&config) != nil || dec.More() || !slices.Equal(config.Modules, modules) {
		return runtimeError()
	}
	return nil
}
