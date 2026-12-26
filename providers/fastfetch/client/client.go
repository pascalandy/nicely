package client

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	tool = "fastfetch"
	// runTimeout bounds each run, because a module can wait for a device or a program.
	runTimeout  = 60 * time.Second
	outputLimit = 32_000_000
	configLimit = 1_000_000
	noConfig    = "none"
)

// Client runs fastfetch through sdk/wrap.
type Client struct {
	Manifest []byte
	Call     provider.Call
}

// Source says what a report holds: named modules, a config file, a preset, or
// the default modules of fastfetch when it is empty.
type Source struct {
	Modules        []string
	Config, Preset string
	// facts asks for the JSON form of each module.
	facts bool
}

// scratch is a private folder of one call. It holds the checked copy of each input.
type scratch struct{ dir string }

func newScratch() (scratch, error) {
	dir, err := os.MkdirTemp("", "ncly-fastfetch-")
	if err != nil {
		return scratch{}, runtimeError()
	}
	return scratch{dir}, nil
}

func (s scratch) remove() { _ = os.RemoveAll(s.dir) }

func (s scratch) write(name string, data []byte) (string, error) {
	path := filepath.Join(s.dir, name)
	if os.WriteFile(path, data, 0o600) != nil {
		return "", runtimeError()
	}
	return path, nil
}

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: tool, Args: args, Manifest: c.Manifest, Timeout: runTimeout, OutputLimit: outputLimit}
}

func (c Client) check(ctx context.Context) error {
	if _, problem := wrap.Check(ctx, c.Call, c.program()); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// run returns stdout. Each call names a config, so fastfetch never loads the one of the user.
func (c Client) run(ctx context.Context, config string, args ...string) ([]byte, error) {
	ended, problem := wrap.Exec(ctx, c.Call, c.program(append([]string{"--config", config}, args...)...))
	if problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return nil, mapStderr(ended.Stderr)
	}
	return ended.Stdout, nil
}

// readInput reads a whole regular file up to limit bytes.
func readInput(path string, limit int64) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, inputError(err, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, inputError(err, path)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, inputError(err, path)
	}
	if int64(len(data)) > limit {
		return nil, Usage("too_large", path)
	}
	return data, nil
}

// selected is a checked source, as arguments of fastfetch.
type selected struct {
	config  string
	args    []string
	modules []string
	// programs are the commands that the config runs.
	programs []Program
}

// choose checks a source. It copies a config into s, so fastfetch reads the text that was checked.
func (c Client) choose(ctx context.Context, s scratch, from Source) (selected, error) {
	given := 0
	for _, set := range []bool{len(from.Modules) > 0, from.Config != "", from.Preset != ""} {
		if set {
			given++
		}
	}
	if given > 1 {
		return selected{}, Usage("one_source", "")
	}
	out := selected{config: noConfig}
	var data []byte
	var err error
	switch {
	case len(from.Modules) > 0:
		out.modules, err = c.names(ctx, from.Modules)
		out.args = []string{"--structure", strings.Join(out.modules, ":")}
		return out, err
	case from.Config != "":
		data, err = readInput(from.Config, configLimit)
	case from.Preset != "":
		data, err = c.preset(ctx, from.Preset)
	default:
		return out, nil
	}
	if err != nil {
		return selected{}, err
	}
	root, programs, err := checkConfig(data)
	if err != nil {
		return selected{}, err
	}
	out.programs = programs
	if from.facts {
		alias(root)
	}
	// A preset can also come from the data folder of the user, so it gets the same checks as a config.
	clean, err := c.shape(ctx, s, root)
	if err == nil && from.facts && !givesFact(root) {
		err = configError("config_no_fact")
	}
	if err != nil {
		return selected{}, err
	}
	out.config, err = s.write("config.jsonc", clean)
	return out, err
}

// quiet is choose for a command that runs no program of a config.
func (c Client) quiet(ctx context.Context, s scratch, from Source) (selected, error) {
	out, err := c.choose(ctx, s, from)
	if err == nil && len(out.programs) > 0 {
		return selected{}, &Error{Code: CodeProgramBlocked, Reason: "program_blocked", Value: out.programs[0].Command}
	}
	return out, err
}
