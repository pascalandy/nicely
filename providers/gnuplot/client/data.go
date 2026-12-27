package client

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var styles = map[string]string{
	"lines": "using 1:2 with lines", "points": "using 1:2 with points",
	"boxes": "using 1:2 with boxes", "boxplot": "using 1:2 with boxplot",
	"histogram": "using 2 with histograms", "errorbars": "using 1:2:3 with yerrorbars",
	"grid": "using 1:2:3 with lines", "heatmap": "using 1:2:3 with pm3d",
	"image": "using 1:2:3 with image",
}

// An unvarying model cannot identify two independent parameters. Gnuplot
// sometimes reports convergence anyway when finite differences introduce noise.
var fitVariable = regexp.MustCompile(`\b[abxy]\b`)

func table(path string, cols int, grid bool, model string) (string, int) {
	raw, err := read(path, 32768)
	if err != nil || raw == "" {
		return "", 0
	}
	var b strings.Builder
	b.WriteString("$D << EOD\n")
	var xs []float64
	var lastY float64
	var first [2]float64
	varying := false
	vars := strings.Join(fitVariable.FindAllString(model, -1), "")
	if model != "" && (!strings.Contains(vars, "a") || !strings.Contains(vars, "b")) {
		return "", 0
	}
	n, row, col := 0, 0, 0
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != cols || n >= 1024 {
			return "", 0
		}
		for _, f := range fields {
			if !numeric(f) {
				return "", 0
			}
		}
		if model != "" && !varying {
			for i := 0; i < cols-1; i++ {
				v, _ := strconv.ParseFloat(fields[i], 64)
				if n == 0 {
					first[i] = v
				} else if v != first[i] && strings.Contains(vars, "xy"[i:i+1]) {
					varying = true
				}
			}
		}
		if grid {
			x, _ := strconv.ParseFloat(fields[0], 64)
			y, _ := strconv.ParseFloat(fields[1], 64)
			if n > 0 && y != lastY {
				if y < lastY || col != len(xs) || col < 2 {
					return "", 0
				}
				row++
				col = 0
				b.WriteByte('\n')
			}
			if row == 0 {
				if col > 0 && x <= xs[col-1] {
					return "", 0
				}
				xs = append(xs, x)
			} else if col >= len(xs) || x != xs[col] {
				return "", 0
			}
			lastY = y
			col++
		}
		b.WriteString(strings.Join(fields, " ") + "\n")
		n++
	}
	if n < 2 || model != "" && !varying || grid && (row < 1 || col != len(xs)) {
		return "", 0
	}
	return b.String() + "EOD\n", n
}

func source(kind, input string) (string, bool) {
	p := plotPlan{vars: " x pi "}
	if kind == "function" || kind == "surface" {
		return p.curves([]string{input}, kind == "surface")
	}
	style, ok := styles[kind]
	if !ok {
		return "", false
	}
	grid := kind == "grid" || kind == "heatmap" || kind == "image"
	cols := 2
	if grid || kind == "errorbars" {
		cols = 3
	}
	block, n := table(input, cols, grid, "")
	cmd := "plot "
	switch kind {
	case "grid":
		cmd = "splot "
	case "heatmap":
		cmd = "set view map\nsplot "
	case "histogram":
		cmd = "set style fill solid\nplot "
	}
	return block + cmd + "$D " + style + " notitle", n > 0
}

// Analyze accepts a bounded two-parameter model or reports column statistics.
func Analyze(ctx context.Context, c provider.Call, m []byte) (map[string]any, *contract.Outcome) {
	p := program(m)
	if _, problem := wrap.Check(ctx, c, p); problem != nil {
		return nil, problem
	}
	fit := c.Path == "gnuplot fit"
	cols := 2
	if fit && c.Args[1] == "xyz" {
		cols = 3
	}
	model := ""
	if fit {
		model = c.Args[2]
	}
	block, n := table(c.Args[0], cols, false, model)
	if n == 0 {
		return nil, bad(c)
	}
	line := "stats $D using 2 nooutput\nset print '-'\nprint STATS_records,STATS_mean,STATS_min,STATS_max"
	keys := []string{"mean", "min", "max"}
	if fit {
		vars, fn, use := " x a b pi ", "f(x)", "1:2"
		if cols == 3 {
			vars += "y "
			fn = "f(x,y)"
			use = "1:2:3"
		} else if c.Args[1] != "xy" {
			return nil, bad(c)
		}
		a, b := c.Args[3], c.Args[4]
		if n < 3 || !numeric(a) || !numeric(b) || !expression(model, vars, 0) {
			return nil, bad(c)
		}
		p.Env["FIT_LOG"] = "/dev/null"
		// Gnuplot's numerical Jacobian can lose the intercept at zero.
		// Accept its closed-form regression only for a full-rank exact line.
		line = ""
		if cols == 2 && strings.Join(strings.Fields(model), "") == "a*x+b" {
			line = fmt.Sprintf(`stats $D using 1:2 nooutput
if (STATS_records == %d && STATS_stddev_x > 0) {
    slope=STATS_slope
    intercept=STATS_intercept
    stats $D using (abs(slope*$1+intercept-$2)) nooutput
    if (STATS_records == %d && STATS_max == 0) {
        set print '-'
        print (STATS_max == 0),slope,intercept,STATS_sumsq
        exit
    }
}
`, n, n)
		}
		// fit otherwise discards imaginary components of complex evaluations.
		g := "g" + fn[1:]
		line += fmt.Sprintf(`set fit quiet maxiter 100
a=%s
b=%s
%s=%s
%s=imag(%s)==0 ? real(%s) : 1/0
fit %s $D using %s via a,b
set print '-'
print FIT_CONVERGED,a,b,FIT_WSSR`, a, b, g, model, fn, g, g, fn, use)
		keys = []string{"a", "b", "wssr"}
	}
	dir, err := os.MkdirTemp("/tmp", "gnuplot-")
	if err != nil {
		_, out := failed(c)
		return nil, out
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if os.WriteFile(dir+"/input.gp", []byte(block+line+"\n"), 0o600) != nil {
		_, out := failed(c)
		return nil, out
	}
	p.Args = []string{"-d", dir + "/input.gp"}
	end, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return nil, problem
	}
	if end.Exit != 0 {
		if fit && fitError.Match(end.Stderr) {
			return nil, bad(c)
		}
		out := end.Failed()
		return nil, &out
	}
	fields := strings.Fields(string(end.Stdout))
	if len(fields) != 4 {
		out := end.Malformed()
		return nil, &out
	}
	if fit && fields[0] != "0" && fields[0] != "1" || !fit && fields[0] != strconv.Itoa(n) {
		out := end.Malformed()
		return nil, &out
	}
	result := map[string]any{"records": n}
	for i, k := range keys {
		v, e := strconv.ParseFloat(fields[i+1], 64)
		if e != nil || math.IsInf(v, 0) || math.IsNaN(v) || k == "wssr" && v < 0 {
			out := end.Malformed()
			return nil, &out
		}
		result[k] = v
	}
	if fit {
		result["converged"] = fields[0] == "1"
	}
	return result, nil
}

// Gnuplot 6.0.6 on xy rows (1,2) through (4,8), starting at a=b=1.
// See testdata/fit-{givens,sing,div}.stderr for 1, a+b and 1/(x-a)+b.
var fitError = regexp.MustCompile(`(?m)line [0-9]+: (Singular matrix in (Givens\(\)|Invert_RtR)|Undefined value during function evaluation)$`)
