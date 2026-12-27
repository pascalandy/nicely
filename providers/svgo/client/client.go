// Package client runs SVGO with isolated configuration and validates its output.
package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	Invalid  contract.Code = "SVGO_INVALID_SVG"
	Conflict contract.Code = "SVGO_OUTPUT_CONFLICT"
)

var (
	ErrInvalid  = errors.New("invalid SVG")
	ErrUsage    = errors.New("invalid argument")
	ErrResponse = errors.New("invalid SVGO response")
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "SVGO failed" }

type Client struct{ Manifest []byte }

func (c Client) program() wrap.Program {
	return wrap.Program{Name: "svgo", Manifest: c.Manifest, Timeout: 30 * time.Second, OutputLimit: 16 << 20, Env: map[string]string{"LC_ALL": "C", "NODE_OPTIONS": ""}}
}

func (c Client) Check(ctx context.Context, call provider.Call) error {
	node := c.program()
	node.Name = "node"
	if _, p := wrap.Check(ctx, call, node); p != nil {
		return &Failure{*p}
	}
	if _, p := wrap.Check(ctx, call, c.program()); p != nil {
		return &Failure{*p}
	}
	return nil
}

// Require a single complete SVG document, including the bytes after its root.
func valid(data []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	seen := false
	for {
		t, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF) && seen && depth == 0
		}
		switch v := t.(type) {
		case xml.StartElement:
			attrs := make(map[xml.Name]bool)
			for _, attr := range v.Attr {
				if attrs[attr.Name] {
					return false
				}
				attrs[attr.Name] = true
			}
			if depth == 0 {
				if seen || v.Name.Local != "svg" || v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg" {
					return false
				}
				seen = true
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) != 0 {
				return false
			}
		case xml.Directive:
			if seen {
				return false
			}
		}
	}
}

func (c Client) run(ctx context.Context, call provider.Call, path string, args ...string) ([]byte, error) {
	// Never let the CLI discover and execute a project svgo.config.js.
	dir, err := os.MkdirTemp("", "svgo-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	config := dir + "/defaults.mjs"
	if err = os.WriteFile(config, []byte("export default {}"), 0o600); err != nil {
		return nil, err
	}
	p := c.program()
	p.Input = path
	p.Args = append([]string{"--config", config, "--no-color"}, args...)
	if path != "" {
		if path == "-" || platform.CheckRegularInput(path) != nil {
			return nil, ErrUsage
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, ErrUsage
		}
		if !valid(data) {
			return nil, ErrInvalid
		}
		// Pass the exact checked bytes, even if the original path changes.
		file := dir + "/drawing.svg"
		if err = os.WriteFile(file, data, 0o600); err != nil {
			return nil, err
		}
		p.Args = append(p.Args, "--input", platform.FileArg(file), "--output", "-")
	}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &Failure{*problem}
	}
	if end.Exit != 0 {
		// sources/probes.txt records the parser diagnostic for malformed SVG.
		if end.Exit == 1 && bytes.HasPrefix(end.Stderr, []byte("SvgoParserError:")) {
			return nil, ErrInvalid
		}
		return nil, &Failure{end.Failed()}
	}
	return end.Stdout, nil
}

func (c Client) URI(ctx context.Context, call provider.Call, path string) (string, error) {
	b, err := c.run(ctx, call, path, "--datauri", "base64")
	if err != nil {
		return "", err
	}
	payload, ok := strings.CutPrefix(string(b), "data:image/svg+xml;base64,")
	data, err := base64.StdEncoding.Strict().DecodeString(payload)
	if !ok || err != nil || !valid(data) {
		return "", ErrResponse
	}
	return string(b), nil
}

var row = regexp.MustCompile(`^ \[ ([a-zA-Z][a-zA-Z0-9-]*) \] .*$`)

func (c Client) Plugins(ctx context.Context, call provider.Call) ([]string, error) {
	b, err := c.run(ctx, call, "", "--show-plugins")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) < 2 || lines[0] != "Currently available plugins:" {
		return nil, ErrResponse
	}
	var names []string
	for _, line := range lines[1:] {
		m := row.FindStringSubmatch(line)
		if m == nil {
			return nil, ErrResponse
		}
		names = append(names, m[1])
	}
	return names, nil
}

type Drawing struct {
	Path string `json:"path"`
	SVG  string `json:"svg"`
}

func (c Client) Folder(ctx context.Context, call provider.Call, path string) ([]Drawing, error) {
	exclude, err := regexp.Compile(call.Flags["exclude"])
	if err != nil {
		return nil, ErrUsage
	}
	drawings := []Drawing{}
	var visit func(string) error
	visit = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return ErrUsage
		}
		for _, entry := range entries {
			name := entry.Name()
			file := strings.TrimRight(dir, "/") + "/" + name
			if entry.IsDir() && call.Flags["recursive"] == "true" {
				if err := visit(file); err != nil {
					return err
				}
				continue
			}
			if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".svg") || call.Flags["exclude"] != "" && exclude.MatchString(name) {
				continue
			}
			b, err := c.run(ctx, call, file)
			if err != nil {
				return err
			}
			if !valid(b) {
				return ErrResponse
			}
			drawings = append(drawings, Drawing{file, string(b)})
		}
		return nil
	}
	err = visit(path)
	return drawings, err
}

type Result struct {
	Bytes     int64
	Overwrite bool
}

func (c Client) Optimize(ctx context.Context, call provider.Call, force bool) (Result, error) {
	input, output := call.Args[0], call.Args[1]
	var args []string
	if call.Flags["pretty"] == "true" {
		args = append(args, "--pretty")
	}
	if s := call.Flags["precision"]; s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 10 {
			return Result{}, ErrUsage
		}
		args = append(args, "--precision", strconv.Itoa(n))
	}
	if output == "-" || platform.CheckDistinctPaths(input, output) != nil {
		return Result{}, ErrUsage
	}
	out := platform.FileOutput{Path: output}
	err := out.Check()
	exists := errors.Is(err, fs.ErrExist)
	if err != nil && !exists {
		return Result{}, ErrUsage
	}
	if exists && !force {
		return Result{Overwrite: true}, fs.ErrExist
	}
	out.Replace = exists
	var b []byte
	produce := func(path string) error {
		data, err := c.run(ctx, call, input, args...)
		if err != nil {
			return err
		}
		if !valid(data) {
			return ErrResponse
		}
		b = data
		if path == "" {
			return nil
		}
		return os.WriteFile(path, b, 0o600)
	}
	if call.Flags["dry-run"] == "true" {
		return Result{Overwrite: exists}, produce("")
	}
	size, err := out.Publish(produce, func(r io.Reader) error {
		actual, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(actual, b) {
			return ErrResponse
		}
		return nil
	})
	if force && errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	return Result{Bytes: size}, err
}
