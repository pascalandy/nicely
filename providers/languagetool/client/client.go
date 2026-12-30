// Package client checks local text with the LanguageTool CLI.
package client

import (
	"context"
	"encoding/json"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Match uses LanguageTool's UTF-16 offsets and lengths.
type Match struct {
	Message string `json:"message"`
	Offset  int    `json:"offset"`
	Length  int    `json:"length"`
	Rule    struct {
		ID string `json:"id"`
	} `json:"rule"`
	Replacements []struct {
		Value string `json:"value"`
	} `json:"replacements"`
}

// Result contains a report and the number of findings or units in it.
type Result struct {
	Language string
	Report   string
	Count    int
	Matches  []Match
}

var modes = map[string]string{
	"check": "--json", "languages": "--list", "tags": "--taggeronly", "unknown": "--list-unknown",
	"detect": "--autoDetect", "bitext": "--bitext", "analyze": "--verbose", "tree": "",
	"lines": "--line-by-line", "profile": "--profile", "apply": "--apply",
}

var code = regexp.MustCompile("^[a-z]{2,3}(-[a-zA-Z0-9]+)*$")

const outputLimit = 16_000_000

// The Arch launcher runs Java for both version probes and checks.
func environment() map[string]string {
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "en_US.UTF-8"
	}
	return map[string]string{"LC_ALL": locale, "LANG": locale, "JAVA_TOOL_OPTIONS": "", "_JAVA_OPTIONS": "", "JDK_JAVA_OPTIONS": "", "CLASSPATH": ""}
}

func invalid(call provider.Call, reason, input string) *contract.Outcome {
	hint := "languagetool.hint"
	if reason == "badCode" {
		hint = "languagetool.codeHint"
	}
	out := provider.Fail(call, contract.UsageInvalid, "languagetool."+reason, hint, map[string]any{"Input": provider.Display(input)})
	return &out
}

func arguments(mode string, call provider.Call) ([]string, *contract.Outcome) {
	flag, ok := modes[mode]
	if !ok {
		return nil, invalid(call, "unreadable", call.Path)
	}
	if mode == "languages" {
		return []string{flag}, nil
	}
	args := []string{"-c", "utf-8"}
	if flag != "" {
		args = append(args, flag)
	}
	if mode != "detect" {
		lang := call.Flags["language"]
		if lang == "" {
			lang = "en-US"
		}
		if !code.MatchString(lang) {
			return nil, invalid(call, "badCode", lang)
		}
		args = append(args, "-l", lang)
	}
	if mode == "bitext" {
		mother := call.Flags["mother"]
		if mother == "" {
			mother = "fr"
		}
		if !code.MatchString(mother) {
			return nil, invalid(call, "badCode", mother)
		}
		args = append(args, "-m", mother)
	}
	return args, nil
}

type budget struct {
	deadline time.Time
}

func (b budget) remaining(ctx context.Context, call provider.Call, path string) (time.Duration, *contract.Outcome) {
	if ctx.Err() != nil {
		return 0, &contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}
	}
	left := time.Until(b.deadline)
	if left <= 0 {
		if path == "" {
			path = call.Path
		}
		return 0, limit(call, path)
	}
	return left, nil
}

// Read shares one deadline across preparation, probes and all child processes.
func Read(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	b := budget{deadline: time.Now().Add(90 * time.Second)}
	return b.read(ctx, call, manifest)
}

func (b budget) read(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	mode := strings.TrimPrefix(call.Path, "languagetool ")
	args, problem := arguments(mode, call)
	if problem != nil {
		return Result{}, problem
	}
	inputs, problem := b.prepare(ctx, call, mode)
	if problem != nil {
		return Result{}, problem
	}
	left, problem := b.remaining(ctx, call, inputs.path)
	if problem != nil {
		return Result{}, problem
	}
	env := environment()
	if _, problem := wrap.Check(ctx, call, wrap.Program{Name: "java", Timeout: left, Manifest: manifest, Env: env, Input: inputs.path}); problem != nil {
		return Result{}, problem
	}
	program := wrap.Program{Name: "languagetool", Manifest: manifest, Env: env, Args: args, Input: inputs.path, OutputLimit: outputLimit}
	if mode == "lines" || mode == "tree" {
		return inputs.batch(ctx, b, call, program, mode)
	}
	return b.run(ctx, call, program, mode, inputs.path, inputs.hasText)
}

// sources/error.txt records the unsupported language diagnostic.
var diagnostics = struct{ unsupported, detected, fatal *regexp.Regexp }{
	regexp.MustCompile(`'([^']+)' is not a language code known to LanguageTool`),
	regexp.MustCompile(`(?m)^Using ([^\r\n]+?) for file `),
	regexp.MustCompile(`(?m)^(Exception in thread "|(?:java|org\.languagetool)\.[A-Za-z0-9_.$]*(?:Exception|Error):)`),
}

func (b budget) run(ctx context.Context, call provider.Call, p wrap.Program, mode, path string, hasText bool) (Result, *contract.Outcome) {
	if path != "" {
		p.Args = append(p.Args, platform.FileArg(path))
	}
	left, problem := b.remaining(ctx, call, p.Input)
	if problem != nil {
		return Result{}, problem
	}
	p.Timeout = left
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return Result{}, problem
	}
	detail := string(ended.Stderr)
	if m := diagnostics.unsupported.FindStringSubmatch(detail); m != nil {
		return Result{}, invalid(call, "badCode", m[1])
	}
	if ended.Exit == 0 && !diagnostics.fatal.MatchString(detail) {
		if result, ok := decode(mode, string(ended.Stdout), detail, hasText); ok {
			return result, nil
		}
		out := ended.Malformed()
		return Result{}, &out
	}
	out := ended.Failed()
	return Result{}, &out
}

var (
	summary = regexp.MustCompile(`(?m)^Unknown words: \[([^\r\n]*)\]\s*\z`)
	rules   = regexp.MustCompile("(?m)^Testing ([0-9]+) rules")
)

func decode(mode, text, detail string, hasText bool) (Result, bool) {
	if !utf8.ValidString(text) {
		return Result{}, false
	}
	r := Result{Report: text}
	switch mode {
	case "check":
		var doc struct {
			Matches  []Match
			Language struct{ Code string }
		}
		if json.Unmarshal([]byte(text), &doc) != nil || doc.Matches == nil || doc.Language.Code == "" {
			return Result{}, false
		}
		for _, m := range doc.Matches {
			if m.Message == "" || m.Rule.ID == "" || m.Offset < 0 || m.Length < 0 || m.Replacements == nil {
				return Result{}, false
			}
		}
		r.Matches = doc.Matches
		r.Count = len(doc.Matches)
	case "languages":
		for line := range strings.Lines(text) {
			fields := strings.Fields(line)
			if len(fields) < 2 || !code.MatchString(fields[0]) {
				return Result{}, false
			}
			r.Count++
		}
		return r, r.Count > 0
	case "tags":
		r.Count = strings.Count(text, "<S> ")
		return r, r.Count > 0 || (!hasText && strings.TrimSpace(text) == "")
	case "profile":
		match := rules.FindStringSubmatch(text)
		if match == nil {
			return Result{}, false
		}
		n, err := strconv.Atoi(match[1])
		r.Count = n
		return r, err == nil
	case "unknown":
		m := summary.FindStringSubmatch(text)
		if m == nil {
			return Result{}, false
		}
		if m[1] != "" {
			r.Count = 1 + strings.Count(m[1], ", ")
		}
	case "apply":
		if hasText && text == "" {
			return Result{}, false
		}
		r.Count = utf8.RuneCountInString(text)
	case "lines":
		r.Count = len(lineHeader.FindAllStringIndex(text, -1))
		return r, text == "" || r.Count > 0
	case "detect":
		m := diagnostics.detected.FindStringSubmatch(detail)
		if m == nil || !utf8.ValidString(m[1]) {
			return Result{}, false
		}
		r.Language = m[1]
		fallthrough
	default:
		r.Count = len(lineHeader.FindAllStringIndex(text, -1))
		if mode == "analyze" {
			if !utf8.ValidString(detail) {
				return Result{}, false
			}
			r.Report += detail
		}
		return r, strings.Contains(text, "Time:")
	}
	return r, true
}
