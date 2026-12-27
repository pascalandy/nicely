// Package client confines gnuplot input to arithmetic plots.
package client

import (
	"context"
	"fmt"
	"io"
	"math"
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
	token      = regexp.MustCompile(`^((sin|cos|tan|exp|log|sqrt|abs|sgn|imag|arg|real|sinh|cosh|atan|asin|acos)[ \t]*\(|\(|\)|ARG[1-9]|f\(x,y\)|f\(x\)|[xyzabc]|pi|` + number + `|\*\*|[-+*/])`)
	plotPrefix = regexp.MustCompile(`^plot[ \t]+`)
	// gnuplot 6.0 patchlevel 6, GNUTERM="dumb 79 25" gnuplot -d -e 'plot 1/0 notitle'.
	// See testdata/undefined.stderr. Unknown failures retain RUNTIME.
	undefined = regexp.MustCompile(`(?m)line [0-9]+: (all points y value undefined!|All points z value undefined)$`)
)

// Accept only complete arithmetic expressions. In particular no strings,
// substitutions, assignments, comments or command separators can reach gnuplot.
func valid(expr string, parameter bool) bool {
	return expression(expr, " x pi ", map[bool]int{true: 1}[parameter]) && strings.Contains(expr, "ARG1") == parameter
}

func numeric(s string) bool {
	if len(s) > 32 || !decimal.MatchString(s) {
		return false
	}
	v, e := strconv.ParseFloat(s, 64)
	return e == nil && math.Abs(v) <= 1e100 && (math.Abs(v) >= 1e-100 || v == 0 && !strings.ContainsAny(strings.Split(strings.ToLower(s), "e")[0], "123456789"))
}

func expression(expr, vars string, args int) bool {
	if len(expr) > 512 {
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
			allowed := numeric(part) || strings.Contains(vars, " "+part+" ") || strings.HasPrefix(part, "ARG") && int(part[3]-'0') <= args
			if !operand || !allowed {
				return false
			}
			operand = false
		}
		unary = strings.HasSuffix(part, "(")
	}
	return depth == 0 && !operand
}

func read(path string, limit int64) (string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return "", nil
	}
	return strings.TrimSpace(string(raw)), err
}

func invalid(call provider.Call) (Chart, *contract.Outcome) {
	out := provider.Fail(call, "GNUPLOT_INVALID_INPUT", "gnuplot.invalid", "gnuplot.hint", nil)
	return Chart{}, &out
}

// Draw checks the prerequisite before reading a script. Only a private copy
// of the validated expression is executed, even if the source changes.
func program(manifest []byte) wrap.Program {
	return wrap.Program{Name: "gnuplot", Manifest: manifest, Timeout: 10 * time.Second, Env: map[string]string{
		"GNUTERM": "dumb 79 25", "LC_ALL": "C", "GNUPLOT_LIB": "", "HOME": "",
		"GDFONTPATH": "", "GNUPLOT_DEFAULT_GDFONT": "", "GNUPLOT_FONTPATH": "", "GNUPLOT_PS_DIR": "",
		"FIT_SCRIPT": "", "FIT_LOG": "", "GNUHELP": "", "PAGER": "", "SHELL": "",
	}}
}

func Draw(ctx context.Context, call provider.Call, manifest []byte) (Chart, *contract.Outcome) {
	p := program(manifest)
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return Chart{}, problem
	}
	plan, problem := prepare(call)
	if problem != nil {
		return Chart{}, problem
	}
	dir, err := os.MkdirTemp("/tmp", "gnuplot-")
	if err != nil {
		return failed(call)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	p.Args = []string{"-d"}
	for i, line := range plan.lines {
		if call.Path == "gnuplot plot" {
			p.Args = append(p.Args, "-e", line)
			continue
		}
		path := fmt.Sprintf("%s/%d.gp", dir, i)
		if os.WriteFile(path, []byte(line+"\n"), 0o600) != nil {
			return failed(call)
		}
		switch call.Path {
		case "gnuplot call":
			p.Args = append(append(p.Args, "-c", path), plan.params...)
		case "gnuplot load":
			p.Args = append(p.Args, "-e", "load '"+path+"'")
		default:
			p.Args = append(p.Args, path)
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
	chart, ok := frames(string(end.Stdout), plan)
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
