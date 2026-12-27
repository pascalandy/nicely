// Package client confines gnuplot input to arithmetic plots.
package client

import (
	"context"
	"io"
	"os"
	"regexp"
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

var (
	decimal = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)
	token   = regexp.MustCompile(`^(sin\(|cos\(|tan\(|exp\(|log\(|sqrt\(|abs\(|\(|\)|ARG1|x|[0-9]+(\.[0-9]*)?|\.[0-9]+|\*\*|[-+*/])`)
)

// Accept only complete arithmetic expressions. In particular no strings,
// substitutions, assignments, comments or command separators can reach gnuplot.
func valid(expr string, parameter bool) bool {
	if len(expr) > 512 || strings.Contains(expr, "ARG1") != parameter {
		return false
	}
	depth, operand := 0, true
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
	}
	return depth == 0 && !operand
}

func script(path string) string {
	if platform.CheckRegularInput(path) != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil || len(data) > 1024 {
		return ""
	}
	expr, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "plot ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(expr)
}

// Draw checks the prerequisite before reading a script. Only a private copy
// of the validated expression is executed, even if the source changes.
func Draw(ctx context.Context, call provider.Call, manifest []byte) (Chart, *contract.Outcome) {
	p := wrap.Program{Name: "gnuplot", Manifest: manifest, Timeout: 10 * time.Second, Env: map[string]string{"GNUTERM": "dumb 79 25", "LC_ALL": "C", "GNUPLOT_LIB": ""}}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return Chart{}, problem
	}
	expr := call.Args[0]
	inline, param := call.Path == "gnuplot plot", call.Path == "gnuplot call"
	if !inline {
		expr = script(expr)
	}
	if !valid(expr, param) || param && (len(call.Args[1]) > 32 || !decimal.MatchString(call.Args[1])) {
		out := provider.Fail(call, "GNUPLOT_INVALID_INPUT", "gnuplot.invalid", "gnuplot.hint", nil)
		return Chart{}, &out
	}
	line := "plot " + expr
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
			p.Args = []string{"-d", "-c", platform.FileArg(path), call.Args[1]}
		}
	}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return Chart{}, problem
	}
	if end.Exit != 0 {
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
	return Chart{text, marks}, marks > 7
}
