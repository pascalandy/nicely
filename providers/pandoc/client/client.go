// Package client runs Pandoc with bounded output and no user-supplied code.
package client

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result counts decoded media bytes or the UTF-8 bytes of a text result.
type Result struct {
	Text  string
	Bytes int
}

var (
	arithmetic       = regexp.MustCompile(`^[0-9+*/%^(). -]{1,256}$`)
	conversionFormat = regexp.MustCompile(`^[a-z][a-z0-9_]*([+-][a-z0-9_]+)*$`)
	format           = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)
)

// Read runs one checked request. Exec includes the prerequisite check.
func Read(ctx context.Context, c provider.Call, manifest []byte) (Result, *contract.Outcome) {
	p := wrap.Program{Name: "pandoc", Manifest: manifest, Timeout: 30 * time.Second, Env: map[string]string{"LC_ALL": "C.UTF-8", "LUA_INIT": "", "LUA_INIT_5_4": "", "PANDOC_DATA_DIR": "/dev/null"}}
	op := strings.TrimPrefix(c.Path, "pandoc ")
	arg := ""
	if len(c.Args) > 0 {
		arg = c.Args[0]
	}
	if !prepare(&p, op, arg, c.Flags) {
		return invalid(c)
	}
	from := cmp.Or(c.Flags["from"], "markdown")
	if op == "media" {
		from = cmp.Or(c.Flags["from"], "docx")
	}
	if op == "media" || op == "convert" && archiveReader(from) {
		dir, err := os.MkdirTemp("", "ncly-pandoc-")
		if err != nil {
			out := provider.Fail(c, contract.Runtime, "pandoc.failure", "pandoc.hint", nil)
			return Result{}, &out
		}
		defer func() { _ = os.RemoveAll(dir) }()
		source, err := snapshot(dir, arg, from)
		if err != nil {
			return invalid(c)
		}
		if source != arg {
			p.Args[len(p.Args)-1] = source
		}
		if op == "media" && mediaWriter(&p, dir) != nil {
			out := provider.Fail(c, contract.Runtime, "pandoc.failure", "pandoc.hint", nil)
			return Result{}, &out
		}
	}
	end, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return Result{}, problem
	}
	if op == "convert" || op == "media" {
		// Pandoc can return success after silently reinterpreting the source bytes.
		if strings.Contains(string(end.Stderr), "is not UTF-8 encoded: falling back to latin1.") {
			return invalid(c)
		}
		// Pandoc 3.11: unsupported extension, XML, DOCX, parse and notebook errors.
		switch end.Exit {
		case 23, 44, 63, 64, 93:
			return invalid(c)
		}
	}
	if end.Exit != 0 {
		for _, pattern := range inputErrors {
			if strings.Contains(string(end.Stderr), pattern) {
				return invalid(c)
			}
		}
		out := end.Failed()
		return Result{}, &out
	}
	result, ok := decode(op, arg, string(end.Stdout))
	if !ok {
		out := end.Malformed()
		return Result{}, &out
	}
	return result, nil
}

// See the refused probes in intake.toml.
var inputErrors = []string{"Unknown input format", "Unknown output format", "Could not find data file", "is not a recognized reader or writer format", "Unknown highlight-style", "JSON parse error:", "invalid expression", "invalid DOCX"}

func invalid(c provider.Call) (Result, *contract.Outcome) {
	out := provider.Fail(c, contract.UsageInvalid, "pandoc.invalid", "pandoc.hint", nil)
	return Result{}, &out
}

func prepare(p *wrap.Program, op, arg string, flags map[string]string) bool {
	switch op {
	case "convert", "media":
		if arg == "-" || platform.CheckRegularInput(arg) != nil {
			return false
		}
		if op == "media" {
			reader := cmp.Or(flags["from"], "docx")
			if !mediaReader(reader) {
				return false
			}
			path := platform.FileArg(arg)
			if !filepath.IsAbs(path) {
				path = "./" + path
			}
			p.Args = []string{"--sandbox", "--from=" + reader, "", "--", path}
			break
		}
		from, to := cmp.Or(flags["from"], "markdown"), cmp.Or(flags["to"], "html")
		if !conversionFormat.MatchString(from) || !conversionFormat.MatchString(to) {
			return false
		}
		writer, _, _ := strings.Cut(to, "+")
		writer, _, _ = strings.Cut(writer, "-")
		switch writer {
		case "pdf", "docx", "odt", "pptx", "epub", "epub2", "epub3", "chunkedhtml":
			return false
		}
		path := platform.FileArg(arg)
		if !filepath.IsAbs(path) {
			path = "./" + path
		}
		p.Args = []string{"--sandbox", "--from=" + from, "--to=" + to, "--", path}
		if flags["standalone"] == "true" {
			p.Args = append([]string{"--standalone"}, p.Args...)
		}
	case "lua":
		if !arithmetic.MatchString(arg) || strings.Contains(arg, "..") || strings.Contains(arg, "--") {
			return false
		}
		p.Env["PANDOC_EXPRESSION"] = arg
		p.Args = []string{"lua", "-E", "-e", evaluate}
	case "inputs", "outputs":
		p.Args = []string{"--list-" + strings.TrimSuffix(op, "s") + "-formats"}
	case "styles", "languages":
		p.Args = []string{"--list-highlight-" + op}
	case "arguments":
		if arg == "" || strings.ContainsAny(arg, "\r\n") {
			return false
		}
		p.Args = []string{"--dump-args", "--", arg}
	case "extensions", "style", "template":
		if !format.MatchString(arg) {
			return false
		}
		key := map[string]string{"extensions": "--list-extensions", "style": "--print-highlight-style", "template": "--print-default-template"}
		p.Args = []string{key[op] + "=" + arg}
	case "data":
		if arg != "abbreviations" && arg != "default.csl" {
			return false
		}
		p.Args = []string{"--print-default-data-file=" + arg}
	default:
		return false
	}
	return true
}

// Use a closed environment even for the restricted arithmetic grammar.
const evaluate = `
local f = load("return (" .. os.getenv("PANDOC_EXPRESSION") .. ")", "expression", "t", {})
local ok, n = pcall(f)
assert(ok and type(n) == "number" and math.abs(n) < math.huge, "invalid expression")
print(n)`

// The sandbox reads the document. Only this fixed writer sees the media bag.
func mediaWriter(p *wrap.Program, dir string) error {
	path := dir + "/bag.lua"
	if err := os.WriteFile(path, []byte(extract), 0o600); err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		path = "./" + path
	}
	p.Args[2] = "--to=" + path
	return nil
}

const extract = `
function Writer()
 local rows = pandoc.List()
 for name, mime, bytes in pandoc.mediabag.items() do
   local hex = bytes:gsub(".", function(c) return string.format("%02x", c:byte()) end)
   rows:insert({name=name, mime=mime, hex=hex})
 end
 return pandoc.json.encode(rows)
end`
