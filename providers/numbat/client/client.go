// Package client evaluates Numbat code with private, offline settings.
package client

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"github.com/pelletier/go-toml/v2"
)

const Invalid contract.Code = "NUMBAT_INVALID_CODE"

type Result struct {
	Text   string
	Number *float64
	Digits int
	Lines  int
}

func arguments(call provider.Call) ([]string, bool) {
	args := []string{"--no-init", "--color", "never", "--pretty-print", "never"}
	switch call.Path {
	case "numbat defaults":
		return []string{"--generate-config"}, true
	case "numbat evaluate":
		for _, expr := range append([]string{call.Args[0]}, call.Lists["then"]...) {
			if strings.TrimSpace(expr) == "" {
				return nil, false
			}
			args = append(args, "--expression="+expr)
		}
	case "numbat run":
		path := call.Args[0]
		if platform.CheckRegularInput(path) != nil {
			return nil, false
		}
		args = append(args, "--", platform.FileArg(path))
		args = append(args, call.Lists["arg"]...)
	}
	return args, true
}

// Execute isolates modules and configuration. The stock config fetches exchange rates at startup.
func Execute(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	p := wrap.Program{Name: "numbat", Manifest: manifest, Timeout: 30 * time.Second}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return Result{}, problem
	}
	args, valid := arguments(call)
	if !valid {
		out := provider.Fail(call, contract.UsageInvalid, "numbat.input", "numbat.fix", nil)
		return Result{}, &out
	}
	home, err := os.MkdirTemp("", "ncly-numbat-*")
	if err != nil {
		return scratch(call)
	}
	defer func() { _ = os.RemoveAll(home) }()
	root := home
	if runtime.GOOS == "darwin" {
		root = filepath.Join(home, "Library", "Application Support")
	}
	dir := filepath.Join(root, "numbat")
	config := filepath.Join(dir, "config.toml")
	defaults := call.Path == "numbat defaults"
	if !defaults {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return scratch(call)
		}
		if err := os.WriteFile(config, []byte("[exchange-rates]\nfetching-policy = \"never\"\n"), 0o600); err != nil {
			return scratch(call)
		}
	}
	p.Args = args
	p.Env = map[string]string{"HOME": home, "XDG_CONFIG_HOME": root, "XDG_CACHE_HOME": home, "XDG_DATA_HOME": home, "NUMBAT_MODULES_PATH": filepath.Join(home, "modules"), "LC_ALL": "C"}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return Result{}, problem
	}
	if end.Exit != 0 {
		return Result{}, failure(call, end)
	}
	if defaults {
		return readDefaults(config, end)
	}
	return decode(end)
}

func scratch(call provider.Call) (Result, *contract.Outcome) {
	out := provider.Fail(call, contract.Runtime, "numbat.scratch", "numbat.space", nil)
	return Result{}, &out
}

// sources/probes.txt records the interpreter's exit 1 diagnostics.
var diagnostics = []string{"error: while parsing", "error: while type checking", "error: runtime error", "error: while resolving imports in", "error: Assertion failed", "error: Could not solve the following constraints:"}

func failure(call provider.Call, end wrap.Ended) *contract.Outcome {
	if end.Exit == 1 && invalidInput(end.Stderr) {
		out := provider.Fail(call, Invalid, "numbat.invalid", "numbat.fix", map[string]any{"Detail": provider.Display(strings.TrimSpace(string(end.Stderr)))})
		return &out
	}
	out := end.Failed()
	return &out
}

func invalidInput(stderr []byte) bool {
	for _, prefix := range diagnostics {
		if bytes.HasPrefix(stderr, []byte(prefix+"\n")) {
			return true
		}
	}
	return bytes.HasPrefix(stderr, []byte("Could not load source file '")) &&
		bytes.HasSuffix(bytes.TrimSpace(stderr), []byte("': stream did not contain valid UTF-8"))
}

func readDefaults(path string, end wrap.Ended) (Result, *contract.Outcome) {
	data, err := os.ReadFile(path)
	var config struct {
		Formatting struct {
			Digits int `toml:"significant-digits"`
		} `toml:"formatting"`
		Rates struct {
			Policy string `toml:"fetching-policy"`
		} `toml:"exchange-rates"`
	}
	if err != nil || toml.Unmarshal(data, &config) != nil || config.Formatting.Digits <= 0 || config.Rates.Policy == "" {
		out := end.Malformed()
		return Result{}, &out
	}
	return Result{Text: strings.TrimSuffix(string(data), "\n"), Digits: config.Formatting.Digits}, nil
}

func decode(end wrap.Ended) (Result, *contract.Outcome) {
	data := end.Stdout
	// Definitions and successful assertions can be silent.
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || len(data) > 0 && data[len(data)-1] != '\n' {
		out := end.Malformed()
		return Result{}, &out
	}
	result := Result{Lines: bytes.Count(data, []byte{'\n'}), Text: strings.TrimSuffix(string(data), "\n")}
	if n, err := strconv.ParseFloat(result.Text, 64); err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
		result.Number = &n
	}
	return result, nil
}
