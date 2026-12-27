package client

import (
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type plotPlan struct {
	lines, params []string
	vars          string
	spatial       bool
}

func bad(call provider.Call) *contract.Outcome { _, p := invalid(call); return p }

func unreadable(c provider.Call) *contract.Outcome {
	out := provider.Fail(c, "GNUPLOT_UNREADABLE_SCRIPT", "gnuplot.unreadable", "gnuplot.pathHint", nil)
	return &out
}

func prepare(c provider.Call) (plotPlan, *contract.Outcome) {
	p := plotPlan{vars: " x pi "}
	args := c.Args
	if len(args) > 10 {
		return p, bad(c)
	}
	switch c.Path {
	case "gnuplot plot":
		line, ok := p.curves(args, false)
		if !ok {
			return p, bad(c)
		}
		p.lines = []string{line}
	case "gnuplot surface", "gnuplot data":
		if c.Path == "gnuplot data" && styles[args[0]] == "" {
			return p, bad(c)
		}
		line, ok := source(args[0], args[1])
		if !ok || (c.Path == "gnuplot surface") != (args[0] == "grid" || args[0] == "surface") {
			return p, bad(c)
		}
		p.spatial = true
		p.lines = []string{line}
	default:
		if c.Path == "gnuplot call" {
			for _, s := range args[1:] {
				if !numeric(s) {
					return p, bad(c)
				}
				n, _ := strconv.ParseFloat(s, 64)
				v := strconv.FormatFloat(n, 'f', -1, 64)
				if !strings.Contains(v, ".") {
					v += ".0"
				}
				p.params = append(p.params, v)
			}
			args = args[:1]
		}
		for _, path := range args {
			raw, err := read(path, 1024)
			if err != nil {
				return p, unreadable(c)
			}
			line, ok := p.script(raw)
			if !ok {
				return p, bad(c)
			}
			p.lines = append(p.lines, line)
		}
	}
	return p, nil
}

func (p *plotPlan) curves(exprs []string, spatial bool) (string, bool) {
	vars, cmd := p.vars, "plot "
	if spatial {
		vars += "y "
		cmd = "splot "
		p.spatial = true
	}
	for _, e := range exprs {
		if !expression(e, vars, len(p.params)) {
			return "", false
		}
	}
	return cmd + strings.Join(exprs, " notitle, ") + " notitle", true
}

func (p *plotPlan) script(raw string) (string, bool) {
	lines := strings.Split(raw, "\n")
	var b strings.Builder
	for i := range p.params {
		name := "ARG" + strconv.Itoa(i+1)
		if !strings.Contains(raw, name) {
			return "", false
		}
		b.WriteString(name + " = real(" + name + ")\n")
	}
	for _, line := range lines[:len(lines)-1] {
		name, expr, ok := strings.Cut(line, "=")
		name, expr = strings.TrimSpace(name), strings.TrimSpace(expr)
		if !ok {
			return "", false
		}
		switch name {
		case "a", "b", "c":
			if !numeric(expr) {
				return "", false
			}
		case "f(x)", "f(x,y)":
			vars := strings.ReplaceAll(strings.ReplaceAll(p.vars, " f(x) ", " "), " f(x,y) ", " ")
			if name == "f(x,y)" {
				vars += "y "
			}
			if !expression(expr, vars, len(p.params)) {
				return "", false
			}
			p.vars = strings.ReplaceAll(strings.ReplaceAll(p.vars, " f(x) ", " "), " f(x,y) ", " ")
		default:
			return "", false
		}
		p.vars += name + " "
		b.WriteString(name + "=" + expr + "\n")
	}
	line := strings.TrimSpace(lines[len(lines)-1])
	spatial := strings.HasPrefix(line, "splot ") || strings.HasPrefix(line, "splot\t")
	if spatial {
		line = line[1:]
	}
	prefix := plotPrefix.FindString(line)
	if prefix == "" {
		return "", false
	}
	expr := strings.TrimSpace(line[len(prefix):])
	plot, ok := p.curves([]string{expr}, spatial)
	return b.String() + plot, ok
}

func frames(raw string, p plotPlan) (Chart, bool) {
	chunks := strings.Split(strings.TrimPrefix(raw, "\f"), "\f")
	if len(chunks) != len(p.lines) {
		return Chart{}, false
	}
	var result Chart
	for _, chunk := range chunks {
		chart, ok := parse(chunk)
		if !ok && p.spatial {
			text := strings.TrimSuffix(chunk, "\n")
			rows := strings.Split(text, "\n")
			if len(rows) != 25 {
				return Chart{}, false
			}
			for _, row := range rows {
				if len(row) != 79 || strings.IndexFunc(row, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
					return Chart{}, false
				}
			}
			chart = Chart{text, strings.Count(text, "*")}
			ok = strings.ContainsAny(text, "*G#+") && strings.TrimSpace(text) != ""
		}
		if !ok {
			return Chart{}, false
		}
		if result.Text != "" {
			result.Text += "\n"
		}
		result.Text += chart.Text
		result.Marks += chart.Marks
	}
	return result, true
}
