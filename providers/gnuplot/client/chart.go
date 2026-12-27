// Package client confines gnuplot input to arithmetic plots.
package client

import (
	"context"
	"io"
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

// Chart holds the terminal image and the number of visible star characters.
type Chart struct {
	Text  string
	Marks int
}

const number = `([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?`

var (
	decimal    = regexp.MustCompile(`^[+-]?` + number + `$`)
	token      = regexp.MustCompile(`^((sin|cos|tan|exp|log|sqrt|abs)[ \t]*\(|\(|\)|ARG1|x|` + number + `|\*\*|[-+*/])`)
	plotPrefix = regexp.MustCompile(`^plot[ \t]+`)
	// gnuplot 6.0 patchlevel 6, GNUTERM="dumb 79 25" gnuplot -d -e 'plot 1/0 notitle'.
	// See testdata/undefined.stderr. Unknown failures retain RUNTIME.
	undefined = regexp.MustCompile(`(?m)line [0-9]+: all points y value undefined!$`)
)

// Accept only complete arithmetic expressions. In particular no strings,
// substitutions, assignments, comments or command separators can reach gnuplot.
func valid(expr string, parameter bool) bool {
	if len(expr) > 512 || strings.Contains(expr, "ARG1") != parameter {
		return false
	}
	expr = strings.Trim(expr, " \t")
	depth, operand, unary := 0, true, true
	for expr != "" {
		part := token.FindString(expr)
		if part == "" {
			return false
		}
		expr = strings.TrimLeft(expr[len(part):], " \t")
		switch {
		case strings.HasSuffix(part, "("):
			if !operand {
				return false
			}
			depth++
		case part == ")":
			if operand || depth == 0 {
				return false
			}
			depth--
		case part == "+" || part == "-":
			if operand && !unary {
				return false
			}
			operand = true
		case part == "*" || part == "**" || part == "/":
			if operand {
				return false
			}
			operand = true
		default:
			if !operand {
				return false
			}
			operand = false
		}
		unary = strings.HasSuffix(part, "(")
	}
	return depth == 0 && !operand
}

func script(path string) (string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil {
		return "", err
	}
	if len(data) > 1024 {
		return "", nil
	}
	line := strings.TrimSpace(string(data))
	prefix := plotPrefix.FindString(line)
	if prefix == "" {
		return "", nil
	}
	return strings.TrimSpace(line[len(prefix):]), nil
}

func invalid(call provider.Call) (Chart, *contract.Outcome) {
	out := provider.Fail(call, "GNUPLOT_INVALID_INPUT", "gnuplot.invalid", "gnuplot.hint", nil)
	return Chart{}, &out
}

// Draw checks the prerequisite before reading a script. Only a private copy
// of the validated expression is executed, even if the source changes.
func Draw(ctx context.Context, call provider.Call, manifest []byte) (Chart, *contract.Outcome) {
	p := wrap.Program{Name: "gnuplot", Manifest: manifest, Timeout: 10 * time.Second, Env: map[string]string{
		"GNUTERM": "dumb 79 25", "LC_ALL": "C", "GNUPLOT_LIB": "", "HOME": "",
		"GDFONTPATH": "", "GNUPLOT_DEFAULT_GDFONT": "", "GNUPLOT_FONTPATH": "", "GNUPLOT_PS_DIR": "",
		"FIT_SCRIPT": "", "FIT_LOG": "", "GNUHELP": "", "PAGER": "", "SHELL": "",
	}}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return Chart{}, problem
	}
	expr := call.Args[0]
	inline, param := call.Path == "gnuplot plot", call.Path == "gnuplot call"
	if !inline {
		var err error
		expr, err = script(expr)
		if err != nil {
			out := provider.Fail(call, "GNUPLOT_UNREADABLE_SCRIPT", "gnuplot.unreadable", "gnuplot.pathHint", nil)
			return Chart{}, &out
		}
	}
	if !valid(expr, param) {
		return invalid(call)
	}
	line := "plot " + expr + " notitle"
	var argument string
	if param {
		raw := call.Args[1]
		if len(raw) > 32 || !decimal.MatchString(raw) {
			return invalid(call)
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return invalid(call)
		}
		// -c supplies a string. Convert once before plot can interpret it as a filename.
		// real() stops at the exponent in a string such as "1e2".
		argument = strconv.FormatFloat(value, 'f', -1, 64)
		if !strings.Contains(argument, ".") {
			argument += ".0"
		}
		line = "ARG1 = real(ARG1)\n" + line
	}
	p.Args = []string{"-d", "-e", line}
	if !inline {
		dir, err := os.MkdirTemp("", "gnuplot-")
		if err != nil {
			return failed(call)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := dir + "/curve.gp"
		if os.WriteFile(path, []byte(line+"\n"), 0o600) != nil {
			return failed(call)
		}
		p.Args = []string{"-d", platform.FileArg(path)}
		if param {
			p.Args = []string{"-d", "-c", platform.FileArg(path), argument}
		}
	}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return Chart{}, problem
	}
	if end.Exit != 0 {
		if undefined.Match(end.Stderr) {
			return invalid(call)
		}
		out := end.Failed()
		return Chart{}, &out
	}
	chart, ok := parse(string(end.Stdout))
	if !ok {
		out := end.Malformed()
		return Chart{}, &out
	}
	return chart, nil
}

func failed(call provider.Call) (Chart, *contract.Outcome) {
	out := provider.Fail(call, contract.Runtime, "gnuplot.failed", "gnuplot.retry", nil)
	return Chart{}, &out
}

func parse(raw string) (Chart, bool) {
	text := strings.TrimSuffix(strings.TrimPrefix(raw, "\f"), "\n")
	rows := strings.Split(text, "\n")
	if len(rows) != 25 || !strings.Contains(rows[1], "+---") || !strings.Contains(rows[22], "---+") {
		return Chart{}, false
	}
	for _, row := range rows {
		if len(row) != 79 || strings.IndexFunc(row, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
			return Chart{}, false
		}
	}
	marks := strings.Count(text, "*")
	return Chart{text, marks}, marks > 0
}
