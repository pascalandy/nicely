// Package client reads GNU Units results using only the installed database.
package client

import (
	"context"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result retains the compact representation, including all mixed-unit components.
type Result struct {
	Text       string
	Values     []float64
	Count      int
	Reciprocal bool
}

var options = map[string]string{
	"units reduce": "-t", "units list": "--list-units", "units compatible": "--conformable",
	"units check": "--check", "units trace": "--check-verbose", "units file": "--unitsfile",
}

func invalid(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, contract.UsageInvalid, "units.invalid", "units.hint", nil)
	return &out
}

// Read keeps operands after -- and disables personal definitions and history.
func Read(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	args := []string{"-f", "", "-H", "", "-q", "--compact", "-1"}
	if call.Path == "units check" {
		args = []string{"-f", "", "-H", ""}
	}
	if system := call.Flags["system"]; system != "" {
		switch system {
		case "gauss", "gaussian", "esu", "emu", "hlu", "natural", "natural-gauss", "hartree", "planck", "planck-red", "si":
			args = append(args, "--units", system)
		default:
			return Result{}, invalid(call)
		}
	}
	if opt := options[call.Path]; opt != "" {
		args = append(args, opt)
	}
	for _, arg := range call.Args {
		if strings.TrimSpace(arg) == "" || strings.ContainsAny(arg, "\r\n\x00") {
			return Result{}, invalid(call)
		}
	}
	args = append(args, "--")
	args = append(args, call.Args...)
	p := wrap.Program{
		Name: "units", Manifest: manifest, Args: args, Timeout: 15 * time.Second,
		Env: map[string]string{"LC_ALL": "C.UTF-8", "LC_CTYPE": "C.UTF-8", "UNITSLOCALEMAP": "", "UNITSFILE": "", "MYUNITSFILE": "", "UNITS_SYSTEM": "", "UNITS_ENGLISH": "", "PAGER": ""},
	}
	e, stop := wrap.Exec(ctx, call, p)
	if stop != nil {
		return Result{}, stop
	}
	text := string(e.Stdout)
	if e.Exit != 0 {
		// GNU Units 2.27 reports operand errors on stdout (sources/units.txt).
		if e.Exit == 1 && (strings.HasPrefix(text, "Unknown unit '") || strings.HasPrefix(text, "Error in '") || strings.HasPrefix(text, "conformability error")) {
			return Result{}, invalid(call)
		}
		out := e.Failed()
		return Result{}, &out
	}
	result, ok := decode(call.Path, text)
	if !ok || len(e.Stderr) > 0 {
		out := e.Malformed()
		return Result{}, &out
	}
	return result, nil
}

// The banner can include dates for local data. Any diagnostics after the
// counts invalidate a check, even if the process exits successfully.
var summary = regexp.MustCompile(`(?m)^([1-9][0-9]*) units, [0-9]+ prefixes, [0-9]+ nonlinear units\n\n\z`)

func decode(path, text string) (Result, bool) {
	if path == "units check" {
		match := summary.FindStringSubmatch(text)
		if match == nil {
			return Result{}, false
		}
		count, err := strconv.Atoi(match[1])
		return Result{Count: count}, err == nil
	}
	if !utf8.ValidString(text) || !strings.HasSuffix(text, "\n") || strings.ContainsAny(text, "\x00\r") {
		return Result{}, false
	}
	text = strings.TrimSuffix(text, "\n")
	if strings.TrimSpace(text) == "" {
		return Result{}, false
	}
	lines := strings.Split(text, "\n")
	r := Result{Text: text, Count: len(lines)}
	switch path {
	case "units convert":
		r.Text, r.Reciprocal = strings.CutPrefix(text, "reciprocal conversion\n")
		for part := range strings.SplitSeq(r.Text, ";") {
			n, err := strconv.ParseFloat(part, 64)
			if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
				return Result{}, false
			}
			r.Values = append(r.Values, n)
		}
		r.Count = len(r.Values)
	case "units file":
		return r, len(lines) == 1 && filepath.IsAbs(text)
	case "units reduce":
		first := strings.Fields(text)[0]
		n, err := strconv.ParseFloat(first, 64)
		return r, strings.Contains(text, " = ") || (err == nil && !math.IsInf(n, 0) && !math.IsNaN(n))
	case "units compatible":
		if text == "No matching units found." {
			return Result{}, true
		}
		for _, line := range lines {
			if len(strings.Fields(line)) != 1 {
				return Result{}, false
			}
		}
	case "units list":
		for _, line := range lines {
			if len(strings.Fields(line)) < 2 || len(line) < 39 {
				return Result{}, false
			}
		}
	case "units trace":
		for _, line := range lines {
			if !strings.HasPrefix(line, "doing ") && !strings.HasPrefix(line, "skipped function ") || !strings.HasSuffix(line, "'") {
				return Result{}, false
			}
		}
	default:
		return Result{}, false
	}
	return r, true
}
