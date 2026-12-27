// Package client runs Docling against local files and reads its offline catalogs.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrInput   = errors.New("invalid document")
	ErrUsage   = errors.New("invalid argument")
	ErrMissing = errors.New("docling unavailable")
	ErrRun     = errors.New("docling failed")
)

type Client struct {
	Path string
	env  []string
}

// Open allows for PyTorch startup, which exceeds wrap.ProbeLimit.
func Open(ctx context.Context, req contract.Requirement) (Client, error) {
	env := runner.Environ(os.Environ(), map[string]string{"HF_HUB_OFFLINE": "1", "TRANSFORMERS_OFFLINE": "1", "NO_COLOR": "1", "COLUMNS": "160", "PYTHONPATH": "", "PYTHONUTF8": "1"})
	check, err := runner.CheckProgram(ctx, "docling", req, env, 90*time.Second)
	if err != nil {
		return Client{}, ErrRun
	}
	if check.Failed() || check.Verdict == runner.ProgramTimedOut {
		return Client{}, ErrMissing
	}
	return Client{check.Path, env}, nil
}

func (c Client) run(ctx context.Context, args ...string) ([]byte, error) {
	stdout, stderr := runner.Capture{Limit: wrap.OutputLimit}, runner.Capture{Limit: wrap.OutputLimit}
	end, err := runner.Run(ctx, runner.Program{Path: c.Path, Args: args, Env: c.env, Stdout: &stdout, Stderr: &stderr})
	if err != nil || end.Exit != 0 || end.Signal != nil || stdout.Over() {
		return nil, ErrRun
	}
	return stdout.Bytes(), nil
}

func (c Client) Models(ctx context.Context) ([]map[string]any, error) {
	b, err := c.run(ctx, "models", "--format", "json")
	var rows []map[string]any
	if err != nil || json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
		return nil, ErrRun
	}
	for _, row := range rows {
		name, _ := row["name"].(string)
		kind, _ := row["kind"].(string)
		if name == "" || (kind != "asr" && kind != "vlm") {
			return nil, ErrRun
		}
	}
	return rows, nil
}

var engineName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]*$")

func (c Client) Options(ctx context.Context, args []string) (string, error) {
	if len(args) < 1 || len(args) > 2 || !slices.Contains([]string{"ocr", "layout", "table-structure"}, args[0]) || len(args) == 2 && !engineName.MatchString(args[1]) {
		return "", ErrUsage
	}
	b, err := c.run(ctx, append([]string{"options", "--no-allow-external-plugins"}, args...)...)
	s := strings.TrimSpace(string(b))
	if err != nil || s == "" || !utf8.Valid(b) {
		return "", ErrRun
	}
	if len(args) == 2 {
		if !strings.Contains(s, "Options of the "+args[0]+" engine '"+args[1]+"'") || !strings.Contains(s, "Default") || !strings.HasSuffix(s, "┘") {
			return "", ErrRun
		}
	} else {
		for line := range strings.SplitSeq(s, "\n") {
			if !engineName.MatchString(line) {
				return "", ErrRun
			}
		}
	}
	return s, nil
}

// StopSignal preserves the interrupt that stopped a Docling process.
func StopSignal(ctx context.Context) contract.Signal {
	return contract.StopSignal(runner.SignalOf(ctx))
}
