package client

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Item struct {
	Path, Message, Err string
}

type Result struct {
	Count, ErrorCount int
	Lines             []string
	Items             []Item
	copyDests         []string
}
type Request struct {
	Verb, Config, Directory, Tags string
	Dry                           bool
}

// baseEnv pins deterministic non-color output and strips inherited organize overrides.
var baseEnv = map[string]string{
	"COLUMNS":                    "4096",
	"NO_COLOR":                   "1",
	"FORCE_COLOR":                "",
	"CLICOLOR_FORCE":             "",
	"ORGANIZE_CONFIG":            "",
	"ORGANIZE_EXIFTOOL_PATH":     "",
	"ORGANIZE_NORMALIZE_UNICODE": "",
	"EDITOR":                     "",
}

func Execute(ctx context.Context, call provider.Call, manifest []byte, r Request) (Result, *contract.Outcome) {
	p := wrap.Program{Name: "organize", Manifest: manifest, Env: baseEnv}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return Result{}, problem
	}
	if r.Verb == "list" {
		p.Args = []string{"list"}
		return invoke(ctx, call, p, r.Verb, 0, "")
	}
	data, cfg := readConfig(r.Config)
	n := len(cfg.Rules)
	if n == 0 {
		return Result{}, invalidConfig(call)
	}
	if r.Verb == "sim" || r.Verb == "run" {
		info, err := os.Stat(r.Directory)
		if err != nil || !info.IsDir() {
			return Result{}, invalidDirectory(call)
		}
		if validateRulePaths(cfg, r.Directory) != nil {
			return Result{}, invalidConfig(call)
		}
		if r.Tags != "" {
			for _, tag := range strings.Split(r.Tags, ",") {
				if !literal.MatchString(tag) || strings.HasPrefix(tag, "-") || strings.TrimSpace(tag) != tag {
					return Result{}, invalidTags(call)
				}
			}
		}
	}
	f, err := os.CreateTemp("", "organize-*.yaml")
	if err != nil {
		return Result{}, failed(call)
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if f.Close() != nil || err != nil {
		return Result{}, failed(call)
	}
	p.Args = []string{"check", f.Name()}
	result, problem := invoke(ctx, call, p, "check", n, "")
	if problem != nil || r.Verb == "check" || r.Dry {
		return result, problem
	}
	if r.Verb == "show" {
		p.Args = []string{"show", f.Name()}
		shown, issue := invoke(ctx, call, p, r.Verb, n, "")
		if issue == nil && strings.Join(shown.Lines, "\n") != strings.TrimSpace(string(data)) {
			return Result{}, failed(call)
		}
		return shown, issue
	} else {
		p.Args = []string{r.Verb, "-F", "jsonl", "-W", platform.FileArg(r.Directory)}
		if r.Tags != "" {
			p.Args = append(p.Args, "--tags", r.Tags)
		}
		p.Args = append(p.Args, f.Name())
		if r.Verb == "run" && call.Flags["force"] != "true" {
			if denied := confirm(ctx, call, r.Directory); denied != nil {
				return Result{}, denied
			}
		}
	}
	if r.Verb != "run" {
		return invoke(ctx, call, p, r.Verb, n, "")
	}
	stage, allCopy, err := stageCopies(data, r.Directory, f.Name())
	if stage != "" {
		defer func() { _ = os.RemoveAll(stage) }()
	}
	if err != nil {
		return Result{}, failed(call)
	}
	result, problem = invoke(ctx, call, p, r.Verb, n, stage)
	if problem == nil && stage != "" {
		actual, err := stagedFiles(stage)
		if err != nil || !verifyStagedCopies(allCopy, result, actual) {
			return Result{}, failed(call)
		}
		published, err := publishCopies(stage, result.Lines, result.Items)
		if err != nil || published != len(actual) {
			return Result{}, failed(call)
		}
	}
	return result, problem
}

func confirm(ctx context.Context, c provider.Call, dir string) *contract.Outcome {
	p := c.Printer
	if c.Mode == contract.Interactive {
		yes, err := tui.Confirm(ctx, c.Stdin, c.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
			Question: p.T("organize.ask"), Facts: []tui.Fact{{Label: p.T("organize.directory"), Value: provider.Display(dir)}},
			Choices: p.T("confirm.choices"), Yes: p.T("confirm.yes"),
		})
		if err != nil {
			return failed(c)
		}
		if yes {
			return nil
		}
	}
	o := provider.Fail(c, contract.ConfirmationRequired, "organize.consent", "organize.authorize", map[string]any{"Directory": provider.Display(dir)})
	return &o
}

func invoke(ctx context.Context, call provider.Call, p wrap.Program, verb string, n int, stage string) (Result, *contract.Outcome) {
	e, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return Result{}, problem
	}
	if e.Exit != 0 {
		o := mapError(call, verb, e)
		return Result{}, &o
	}
	if len(bytes.TrimSpace(e.Stderr)) > 0 {
		return Result{}, failed(call)
	}
	result, ok := decode(verb, e.Stdout, n, stage)
	if !ok {
		if verb == "sim" || verb == "run" {
			return Result{}, failed(call)
		}
		o := e.Malformed()
		return Result{}, &o
	}
	return result, nil
}

func decode(verb string, data []byte, n int, stage string) (Result, bool) {
	text := strings.TrimSpace(string(data))
	res := Result{Count: n, Lines: []string{}}
	switch verb {
	case "check":
		return res, strings.HasPrefix(text, "No problems found in ")
	case "show":
		for _, line := range strings.Split(text, "\n") {
			res.Lines = append(res.Lines, strings.TrimRight(line, " "))
		}
		return res, strings.HasPrefix(text, "rules:")
	case "list":
		lines := strings.Split(text, "\n")
		if len(lines) < 4 || !strings.HasPrefix(text, "┏") || !strings.Contains(lines[1], "Config") || !strings.HasSuffix(text, "┘") {
			return res, false
		}
		seen := map[string]bool{}
		for _, line := range lines[3 : len(lines)-1] {
			parts := strings.Split(line, "│")
			if len(parts) != 4 {
				return res, false
			}
			name := strings.TrimSpace(parts[2])
			if name == "" {
				return res, false
			}
			if !seen[name] {
				res.Lines = append(res.Lines, name)
				seen[name] = true
			}
		}
		res.Count = len(res.Lines)
		return res, true
	default:
		return report(text, verb == "sim", stage)
	}
}

type event struct {
	Type, Path, Msg, Level string
	Sender                 string `json:"sender"`
	Simulate               *bool
	Success                *int `json:"success_count"`
	Errors                 *int `json:"error_count"`
	Fail                   bool
}

func report(text string, sim bool, stage string) (Result, bool) {
	res := Result{Lines: []string{}, Items: []Item{}}
	lines := strings.Split(text, "\n")
	okMsgs, errMsgs := 0, 0
	for i, line := range lines {
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || e.Fail {
			return res, false
		}
		switch {
		case i == 0:
			if e.Type != "START" || e.Simulate == nil || *e.Simulate != sim || e.Level == "error" {
				return res, false
			}
		case i == len(lines)-1:
			if e.Type != "REPORT" || e.Level == "error" || e.Success == nil || *e.Success < 0 || e.Errors == nil || *e.Errors < 0 {
				return res, false
			}
			if sim && *e.Errors != 0 {
				return res, false
			}
			if !sim && (errMsgs != *e.Errors || (*e.Success > 0 && okMsgs == 0)) {
				return res, false
			}
			res.Count = *e.Success
			res.ErrorCount = *e.Errors
			return res, true
		default:
			if e.Type != "MSG" || strings.TrimSpace(e.Path) == "" || strings.TrimSpace(e.Msg) == "" {
				return res, false
			}
			if stage != "" && strings.TrimSpace(e.Sender) == "" {
				return res, false
			}
			res.Lines = append(res.Lines, e.Path+": "+e.Msg)
			if e.Level == "error" {
				if sim {
					return res, false
				}
				res.Items = append(res.Items, Item{Path: e.Path, Err: e.Msg})
				errMsgs++
				continue
			}
			if stage != "" && e.Sender == "copy" {
				rel, ok := stagedCopyDest(stage, e.Msg)
				if !ok {
					return res, false
				}
				res.copyDests = append(res.copyDests, rel)
			}
			res.Items = append(res.Items, Item{Path: e.Path, Message: e.Msg})
			okMsgs++
		}
	}
	return res, false
}
