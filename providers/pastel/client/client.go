// Package client runs Pastel without terminal input or an external picker.
package client

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result holds Pastel's output without its final newline.
type Result struct {
	Output string
	Lines  int
}

func valid(op string, args []string) bool {
	for i, s := range args {
		if strings.TrimSpace(s) == "" || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return false
		}
		if op == "paint" && i == 1 {
			continue
		}
		if s == "-" || strings.EqualFold(strings.TrimSpace(s), "pick") {
			return false
		}
	}
	switch op {
	case "distinct":
		n, err := strconv.Atoi(args[0])
		return err == nil && n >= 2 && n <= 64
	case "gray", "lighten", "darken", "saturate", "desaturate", "rotate", "set":
		index := 0
		if op == "set" {
			index = 1
		}
		n, err := strconv.ParseFloat(args[index], 64)
		return err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && (op == "rotate" || op == "set" || n >= 0 && n <= 1)
	}
	return true
}

// See intake.toml experiments with badcolor, foo and an unknown format.
var inputErrors = []string{"[pastel error]: Could not parse color ", "[pastel error]: Could not parse number ", "error: invalid value "}

func invalid(call provider.Call) *contract.Outcome {
	problem := provider.Fail(call, contract.UsageInvalid, "pastel.error.input", "pastel.hint.input", nil)
	return &problem
}

// Run checks the executable and validates output before returning a result.
func Run(ctx context.Context, call provider.Call, manifest []byte, op string) (Result, *contract.Outcome) {
	if !valid(op, call.Args) {
		return Result{}, invalid(call)
	}
	mode := "off"
	if op == "paint" {
		mode = "24bit"
	}
	program := wrap.Program{Name: "pastel", Manifest: manifest, Timeout: 30 * time.Second, Args: append([]string{"--color-mode", mode, op, "--"}, call.Args...)}
	ended, problem := wrap.Exec(ctx, call, program)
	if problem != nil {
		return Result{}, problem
	}
	if ended.Exit != 0 {
		for _, prefix := range inputErrors {
			if strings.HasPrefix(string(ended.Stderr), prefix) {
				return Result{}, invalid(call)
			}
		}
		failure := ended.Failed()
		return Result{}, &failure
	}
	out := strings.TrimSuffix(string(ended.Stdout), "\n")
	lines := strings.Split(out, "\n")
	if !wellFormed(op, call.Args, lines) {
		failure := provider.Fail(call, contract.Runtime, "pastel.error.runtime", "pastel.hint.runtime", nil)
		return Result{}, &failure
	}
	return Result{Output: out, Lines: len(lines)}, nil
}

var (
	escape   = regexp.MustCompile(`\x1b\[38;(5;[0-9]+|2;[0-9]+;[0-9]+;[0-9]+)m`)
	color    = regexp.MustCompile(`^hsla?\([0-9]+,[0-9]+\.[0-9]+%,[0-9]+\.[0-9]+%(,[0-9]+(\.[0-9]+)?)?\)$`)
	name     = regexp.MustCompile(`^[a-z]+$`)
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)
)

func wellFormed(op string, args, lines []string) bool {
	n := len(args)
	switch op {
	case "colorcheck":
		out := strings.Join(lines, "\n")
		return strings.Contains(out, "8-bit mode:") && strings.Contains(out, "24-bit mode:") && strings.Contains(out, "\x1b[38;2;")
	case "paint":
		return len(lines) == 1 && strings.HasPrefix(lines[0], "\x1b[38;2;") && strings.HasSuffix(lines[0], "m"+args[1]+"\x1b[0m")
	case "list":
		if len(lines) < 2 {
			return false
		}
		for _, line := range lines {
			if !name.MatchString(line) {
				return false
			}
		}
		return true
	case "format":
		// Pastel concatenates escape sequences without line breaks.
		if strings.HasSuffix(args[0], "-escapecode") {
			return len(lines) == 1 && len(escape.FindAllString(lines[0], -1)) == n-1 && escape.ReplaceAllString(lines[0], "") == ""
		}
		if len(lines) != n-1 {
			return false
		}
		for _, line := range lines {
			if line == "" || !utf8.ValidString(line) || args[0] == "hex" && !hexColor.MatchString(line) {
				return false
			}
		}
		return true
	case "distinct":
		n, _ = strconv.Atoi(args[0])
	case "gradient", "random":
		n = 10
	case "set":
		n -= 2
	case "colorblind", "lighten", "darken", "saturate", "desaturate", "rotate", "mix", "sort-by":
		n--
	}
	if len(lines) != n {
		return false
	}
	for _, line := range lines {
		if !color.MatchString(line) {
			return false
		}
	}
	return true
}
