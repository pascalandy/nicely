// Package client feeds one HTML stream to Trafilatura.
package client

import (
	"context"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result holds one extracted Trafilatura document, its normalized format name,
// and optional deterministic text and metadata parsed from structured formats.
type Result struct {
	Content  string
	Format   string
	Text     string
	Metadata *Metadata
}

// processEnv strips Python interpreter and proxy variables before calling Trafilatura.
// For example, PYTHONWARNINGS=error turns urllib3's PySocks DependencyWarning into exit 1.
// Both wrap.Check and runner.Run share this map.
var processEnv = map[string]string{
	"PYTHONWARNINGS":     "",
	"PYTHONPATH":         "",
	"PYTHONSTARTUP":      "",
	"PYTHONHOME":         "",
	"PYTHONUSERBASE":     "",
	"PYTHONINSPECT":      "",
	"PYTHONDEVMODE":      "",
	"PYTHONFAULTHANDLER": "",
	"PYTHONCASEOK":       "",
	"PYTHONOPTIMIZE":     "",
	"PYTHONBREAKPOINT":   "",
	"PYTHONMALLOC":       "",
	"PYTHONHASHSEED":     "",
	"http_proxy":         "",
	"https_proxy":        "",
	"all_proxy":          "",
	"HTTP_PROXY":         "",
	"HTTPS_PROXY":        "",
	"ALL_PROXY":          "",
	"PYTHONIOENCODING":   "utf-8",
	"PYTHONUTF8":         "1",
}

// Extract validates inputs, checks the Trafilatura executable, runs extraction
// with a sanitized environment, and rejects empty or malformed documents.
func Extract(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	fail := func(err error) (Result, *contract.Outcome) {
		return Result{}, outcomeFor(call, err)
	}
	format := call.Flags["format"]
	var args []string
	switch format {
	case "", "text":
		format = "text"
	case "markdown", "xml", "xmltei", "json", "csv", "html":
		args = append(args, "--"+format)
	default:
		return fail(&UsageError{Key: "invalid_format"})
	}
	language := call.Flags["target-language"]
	if language != "" {
		if len(language) != 2 || language[0] < 'a' || language[0] > 'z' || language[1] < 'a' || language[1] > 'z' {
			return fail(&UsageError{Key: "invalid_language"})
		}
		args = append(args, "--target-language", language)
	}
	if len(call.Args) != 1 {
		return fail(&UsageError{Key: "bad"})
	}
	if call.Flags["precision"] == "true" && call.Flags["recall"] == "true" {
		return fail(&UsageError{Key: "conflict"})
	}
	for _, k := range []string{"links", "images", "formatting", "with-metadata", "precision", "recall"} {
		if call.Flags[k] == "true" {
			args = append(args, "--"+k)
		}
	}
	// Validate and open file inputs before probing the executable so invalid
	// inputs are refused with TRAFILATURA_INPUT rather than PREREQ_MISSING.
	input := call.Stdin
	if path := call.Args[0]; path != "-" {
		if platform.CheckRegularInput(path) != nil {
			return fail(&InputError{Path: path})
		}
		f, err := os.Open(path)
		if err != nil {
			return fail(&InputError{Path: path})
		}
		defer func() { _ = f.Close() }()
		input = f
	}
	// Pass the handler's ctx (not a deadline child) to wrap.Check so a probe
	// timeout never misreads as a signal.
	check, o := wrap.Check(ctx, call, wrap.Program{
		Name:     "trafilatura",
		Manifest: manifest,
		Env:      processEnv,
		Timeout:  10 * time.Second,
	})
	if o != nil {
		return Result{}, o
	}
	work, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	env := runner.Environ(os.Environ(), processEnv)
	run := func(format string, args []string, input io.Reader) (Result, *contract.Outcome) {
		// wrap.Program has no stdin field. Use the checked path with the SDK runner.
		out := runner.Capture{Limit: 8 << 20}
		diagnostics := runner.Capture{Limit: 64 << 10}
		end, err := runner.Run(work, runner.Program{
			Path:   check.Path,
			Args:   args,
			Stdin:  input,
			Stdout: &out,
			Stderr: &diagnostics,
			Env:    env,
		})
		if ctx.Err() != nil {
			return Result{}, &contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}
		}
		if err != nil || end.Exit != 0 || end.Signal != nil {
			return fail(&RuntimeError{Detail: "trafilatura process failed"})
		}
		if stderrErr := matchStderr(diagnostics.Bytes(), language); stderrErr != nil {
			return fail(stderrErr)
		}
		if language != "" && diagnostics.Over() {
			return fail(&RuntimeError{Detail: "stderr overflow while checking language detector"})
		}
		if out.Over() || !utf8.Valid(out.Bytes()) {
			return fail(&RuntimeError{Detail: "invalid or oversized stdout"})
		}
		content := string(out.Bytes())
		if strings.TrimSpace(content) == "" {
			return fail(&EmptyError{Format: format})
		}
		parsed, valid := parseDocument(format, content)
		if !valid {
			return fail(&RuntimeError{Detail: "malformed " + format + " output"})
		}
		if strings.TrimSpace(parsed.Text) == "" {
			return fail(&EmptyError{Format: format})
		}
		res := Result{Content: content, Format: format}
		if format != "text" && format != "markdown" {
			res.Text = parsed.Text
			res.Metadata = parsed.Metadata
		}
		return res, nil
	}
	if format != "text" && format != "markdown" {
		return run(format, args, input)
	}
	// Text and Markdown merge comments into the output. Feed the same stream
	// to JSON to check the main article without buffering or rereading stdin.
	options := args
	if format == "markdown" {
		options = args[1:]
	}
	if input == nil {
		input = strings.NewReader("")
	}
	reader, writer := io.Pipe()
	checked := make(chan *contract.Outcome, 1)
	go func() {
		defer func() { _ = reader.Close() }()
		_, failure := run("json", append([]string{"--json"}, options...), reader)
		checked <- failure
	}()
	result, failure := run(format, args, io.TeeReader(input, writer))
	_ = writer.Close()
	validation := <-checked
	if chosen := selectFailure(failure, validation); chosen != nil {
		return Result{}, chosen
	}
	return result, nil
}
