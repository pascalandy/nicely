package client

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func environment(tmp string) map[string]string {
	env := map[string]string{}
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO") || strings.HasPrefix(name, "XDG_") {
			env[name] = ""
		}
	}
	for _, name := range []string{"HOME", "GOPATH", "GOMODCACHE", "GOCACHE", "GOBIN", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		env[name] = filepath.Join(tmp, name)
	}
	env["GOTOOLCHAIN"] = "local"
	env["GOENV"] = "off"
	env["GOWORK"] = "off"
	env["GOPROXY"] = "off"
	env["GOSUMDB"] = "off"
	env["GOVCS"] = "*:off"
	env["GOAUTH"] = "off"
	env["CGO_ENABLED"] = "0"
	env["GOFLAGS"] = "-buildvcs=false -modcacherw"
	env["LC_ALL"] = "C"
	return env
}

// Run executes only the operation prepared for this call.
func (p Plan) Run(ctx context.Context, c provider.Call) (string, *contract.Outcome) {
	tmp, err := os.MkdirTemp(p.Parent, ".ncly-go-")
	if err != nil {
		return "", failed(c)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	resolved, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return "", failed(c)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", failed(c)
	}
	dir := filepath.Join(abs, "project")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", failed(c)
	}
	if p.Input == "project" {
		if within(p.Source, tmp) || os.CopyFS(dir, os.DirFS(p.Source)) != nil || !validTree(dir) {
			return "", invalid(c)
		}
	}
	prog := p.program
	prog.Env = environment(abs)
	configure(&prog, p.Words, dir)
	if p.Words == "bug" {
		// On macOS Go invokes /usr/bin/open even with an empty search path.
		if runtime.GOOS != "linux" || os.Symlink(p.Source, filepath.Join(abs, "go")) != nil {
			return "", failed(c)
		}
		prog.Env["PATH"] = abs
		prog.Env["BROWSER"] = ""
		prog.Env["DISPLAY"] = ""
	}
	if p.Words == "telemetry local" {
		mode := filepath.Join(prog.Env["XDG_CONFIG_HOME"], "go", "telemetry")
		if os.MkdirAll(mode, 0o700) != nil || os.WriteFile(filepath.Join(mode, "mode"), []byte("off"), 0o600) != nil {
			return "", failed(c)
		}
	}
	if p.Input == "binary" {
		prog.Args = append(prog.Args, platform.FileArg(p.Source))
	} else {
		prog.Args = append([]string{"-C", dir}, prog.Args...)
	}
	if strings.HasPrefix(p.Words, "work ") && !strings.HasPrefix(p.Words, "work init") {
		prog.Env["GOWORK"] = filepath.Join(dir, "go.work")
	}
	if p.Words == "install ." {
		prog.Env["GOBIN"] = filepath.Join(dir, "bin")
		if err := os.Mkdir(prog.Env["GOBIN"], 0o700); err != nil {
			return "", occupied(c)
		}
	}
	if strings.HasPrefix(p.Words, "get ") || strings.HasPrefix(p.Words, "mod tidy") || strings.HasPrefix(p.Words, "mod download") {
		proxy, err := proxyURL(dir, abs)
		if err != nil {
			return "", invalid(c)
		}
		prog.Env["GOPROXY"] = proxy
	}
	if p.Words == "clean -fuzzcache" && stageFuzz(dir, prog.Env["GOCACHE"]) != nil {
		return "", failed(c)
	}
	e, issue := wrap.Exec(ctx, c, prog)
	if issue != nil {
		return "", issue
	}
	diff := p.Words == "mod tidy -diff" && e.Exit == 1 && strings.HasPrefix(string(e.Stdout), "diff ")
	if e.Exit != 0 && !diff {
		return "", upstream(c, e)
	}
	if p.Words == "clean -fuzzcache" {
		if _, err := os.Stat(filepath.Join(prog.Env["GOCACHE"], "fuzz")); !os.IsNotExist(err) {
			return "", failed(c)
		}
	}
	report := strings.TrimSpace(string(e.Stdout))
	if p.Words == "mod download -json {}" {
		report, err = saveModule(report, dir, prog.Env["GOMODCACHE"])
		if err != nil {
			return "", failed(c)
		}
	}
	if p.Words == "run ." {
		report = strings.TrimSpace(report + " " + string(e.Stderr))
	}
	if p.Words == "bug" {
		_, body, ok := strings.Cut(report, "### What did you do?")
		if !ok || !strings.Contains(body, "### What did you expect to see?") {
			return "", failed(c)
		}
		report = "### What did you do?" + body
	}
	if strings.Contains(p.Words, " -n ") {
		report = strings.TrimSpace(report + " " + string(e.Stderr))
	}
	if strings.HasPrefix(p.Words, "telemetry ") {
		path := filepath.Join(prog.Env["XDG_CONFIG_HOME"], "go", "telemetry", "mode")
		b, err := os.ReadFile(path)
		if err != nil || !strings.HasPrefix(string(b), strings.TrimPrefix(p.Words, "telemetry ")+" ") || os.WriteFile(filepath.Join(dir, "mode"), b, 0o600) != nil {
			return "", failed(c)
		}
	}
	if !validReport(p.Words, report) {
		return "", failed(c)
	}
	if p.Write {
		if !validTree(dir) || !artifacts(p.Words, dir) || ctx.Err() != nil {
			return "", failed(c)
		}
		if strings.HasPrefix(p.Words, "mod edit ") || strings.HasPrefix(p.Words, "work edit ") || strings.HasPrefix(p.Words, "get ") {
			kind, _, _ := strings.Cut(p.Words, " ")
			if kind == "get" {
				kind = "mod"
			}
			content, err := os.ReadFile(filepath.Join(dir, "go."+kind))
			if err != nil || len(content) == 0 || !utf8.Valid(content) || len(content) > wrap.OutputLimit {
				return "", failed(c)
			}
			report = strings.TrimSpace(string(content))
		}
		if err := publishDirectory(dir, p.Output); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return "", occupied(c)
			}
			return "", failed(c)
		}
	}
	return report, nil
}

func failed(c provider.Call) *contract.Outcome { return fail(c, contract.Runtime, "failed") }

func upstream(c provider.Call, e wrap.Ended) *contract.Outcome {
	// Go writes failing test diagnostics to stdout. Never include the process environment.
	if c.Path == "go test" && strings.Contains(string(e.Stdout), "--- FAIL:") {
		o := provider.Fail(c, contract.Runtime, "go.test-failed", "go.test-hint", map[string]any{"Report": provider.Display(string(e.Stdout))})
		return &o
	}
	return failed(c)
}

var release = regexp.MustCompile(`^go version go[0-9]+\.[0-9]+\S* [a-z0-9]+/[a-z0-9]+$`)

func validReport(words, text string) bool {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return false
	}
	switch words {
	case "version":
		return release.MatchString(text)
	case "help":
		return strings.Contains(text, "The commands are:")
	case "telemetry":
		return text == "local" || text == "on" || text == "off"
	case "mod verify":
		return text == "all modules verified"
	case "env -changed -json GOOS GOARCH CGO_ENABLED":
		var values map[string]any
		if json.Unmarshal([]byte(text), &values) != nil || values == nil {
			return false
		}
		for key, value := range values {
			if key != "GOOS" && key != "GOARCH" && key != "CGO_ENABLED" {
				return false
			}
			if _, ok := value.(string); !ok {
				return false
			}
		}
		return true
	case "mod edit -json", "work edit -json", "env -json GOOS GOARCH GOVERSION":
		var fields map[string]any
		if json.Unmarshal([]byte(text), &fields) != nil {
			return false
		}
		if words == "mod edit -json" {
			return fields["Module"] != nil
		}
		if words == "work edit -json" {
			return fields["Go"] != nil
		}
		return fields["GOOS"] != nil && fields["GOARCH"] != nil && fields["GOVERSION"] != nil
	}
	return text != "" || !strings.HasPrefix(words, "list") && !strings.HasPrefix(words, "doc") && !strings.HasPrefix(words, "version") && words != "tool"
}

// Coverage reads the optional statement percentage from a Go test report.
func (p Plan) Coverage(report string) (float64, bool) {
	if p.Words != "test -cover ." {
		return 0, false
	}
	_, tail, ok := strings.Cut(report, "coverage: ")
	if !ok {
		return 0, false
	}
	value, _, ok := strings.Cut(tail, "% of statements")
	if !ok {
		return 0, false
	}
	pct, err := strconv.ParseFloat(value, 64)
	return pct, err == nil && pct >= 0 && pct <= 100
}
