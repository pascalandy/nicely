// Package client feeds one HTML stream to Trafilatura.
package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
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

type Result struct{ Content, Format string }

func Extract(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	fail := func(code contract.Code, key string) (Result, *contract.Outcome) {
		o := provider.Fail(call, code, "trafilatura."+key, "trafilatura."+key+"_hint", nil)
		return Result{}, &o
	}
	format := call.Flags["format"]
	var args []string
	switch format {
	case "", "text":
		format = "text"
	case "markdown", "xml", "xmltei", "json", "csv", "html":
		args = append(args, "--"+format)
	default:
		return fail(contract.UsageInvalid, "invalid_format")
	}
	language := call.Flags["target-language"]
	if language != "" {
		if len(language) != 2 || language[0] < 'a' || language[0] > 'z' || language[1] < 'a' || language[1] > 'z' {
			return fail(contract.UsageInvalid, "invalid_language")
		}
		args = append(args, "--target-language", language)
	}
	if len(call.Args) != 1 {
		return fail(contract.UsageInvalid, "bad")
	}
	if call.Flags["precision"] == "true" && call.Flags["recall"] == "true" {
		return fail(contract.UsageInvalid, "conflict")
	}
	for _, k := range []string{"links", "images", "formatting", "with-metadata", "precision", "recall"} {
		if call.Flags[k] == "true" {
			args = append(args, "--"+k)
		}
	}
	work, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	check, o := wrap.Check(work, call, wrap.Program{Name: "trafilatura", Manifest: manifest, Timeout: 10 * time.Second})
	if o != nil {
		return Result{}, o
	}
	input := call.Stdin
	if path := call.Args[0]; path != "-" {
		if platform.CheckRegularInput(path) != nil {
			return fail("TRAFILATURA_INPUT", "bad")
		}
		f, err := os.Open(path)
		if err != nil {
			return fail("TRAFILATURA_INPUT", "bad")
		}
		defer func() { _ = f.Close() }()
		input = f
	}
	run := func(format string, args []string, input io.Reader) (Result, *contract.Outcome) {
		// wrap.Program has no stdin field. Use the checked path with the SDK runner.
		out := runner.Capture{Limit: 8 << 20}
		diagnostics := runner.Capture{Limit: 64 << 10}
		end, err := runner.Run(work, runner.Program{Path: check.Path, Args: args, Stdin: input, Stdout: &out, Stderr: &diagnostics, Env: runner.Environ(os.Environ(), map[string]string{"PYTHONIOENCODING": "utf-8"})})
		if ctx.Err() != nil {
			return Result{}, &contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}
		}
		if err != nil || end.Exit != 0 || end.Signal != nil || out.Over() || !utf8.Valid(out.Bytes()) {
			return fail(contract.Runtime, "failed")
		}
		// Trafilatura 2.4.0 exits successfully with unfiltered text (sources/detector.txt).
		if language != "" {
			if diagnostics.Over() {
				return fail(contract.Runtime, "failed")
			}
			if bytes.Contains(diagnostics.Bytes(), []byte("Language detector not installed, skipping detection")) {
				return fail(contract.PrereqMissing, "detector")
			}
		}
		content := string(out.Bytes())
		if strings.TrimSpace(content) == "" {
			return fail("TRAFILATURA_EMPTY", "empty")
		}
		text, valid := article(format, content)
		if !valid {
			return fail(contract.Runtime, "failed")
		}
		if strings.TrimSpace(text) == "" {
			return fail("TRAFILATURA_EMPTY", "empty")
		}
		return Result{content, format}, nil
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
	if failure != nil {
		return Result{}, failure
	}
	if validation != nil {
		return Result{}, validation
	}
	return result, nil
}

func article(format, s string) (string, bool) {
	switch format {
	case "json":
		var doc struct {
			Text *string `json:"text"`
		}
		if json.Unmarshal([]byte(s), &doc) != nil || doc.Text == nil {
			return "", false
		}
		return *doc.Text, true
	case "csv":
		r := csv.NewReader(strings.NewReader(s))
		r.Comma = '\t'
		rows, err := r.ReadAll()
		if err != nil || len(rows) != 1 || len(rows[0]) != 18 {
			return "", false
		}
		if rows[0][7] == "null" {
			return "", true
		}
		return rows[0][7], true
	case "html", "xml", "xmltei":
		root := map[string]string{"html": "html", "xml": "doc", "xmltei": "TEI"}[format]
		body := "body"
		if format == "xml" {
			body = "main"
		}
		d := xml.NewDecoder(strings.NewReader(s))
		if format == "html" {
			d.Entity = xml.HTMLEntity
		}
		var text strings.Builder
		depth, inside, roots, skip := 0, 0, 0, 0
		for {
			token, err := d.Token()
			if errors.Is(err, io.EOF) {
				return text.String(), roots == 1 && depth == 0
			}
			if err != nil {
				return "", false
			}
			switch v := token.(type) {
			case xml.StartElement:
				if depth == 0 {
					roots++
					if v.Name.Local != root {
						return "", false
					}
				}
				depth++
				if format == "html" && v.Name.Local == "section" && attr(v, "class") == "comments" && skip == 0 {
					skip = depth
				}
				if (format == "xmltei" && v.Name.Local == "div" && attr(v, "type") == "entry") || (format != "xmltei" && v.Name.Local == body) {
					inside = depth
				}
			case xml.EndElement:
				if depth == skip {
					skip = 0
				}
				if depth == inside {
					inside = 0
				}
				depth--
			case xml.CharData:
				if depth == 0 && len(bytes.TrimSpace(v)) > 0 {
					return "", false
				}
				if inside > 0 && skip == 0 {
					text.Write(v)
				}
			}
		}
	}
	return s, true
}

func attr(element xml.StartElement, name string) string {
	for _, a := range element.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
