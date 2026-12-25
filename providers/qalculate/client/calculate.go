package client

import (
	"context"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pascalandy/nicely/sdk/provider"
)

// refusal is the error of a shadow. It keeps an expression such as 2command("id") from a result.
const refusal = "ncly refuses this function"

// shadows replaces the functions that start a program or write a file, before any expression runs.
const shadows = "function command error(\"" + refusal + "\")\nfunction export error(\"" + refusal + "\")\nfunction plot error(\"" + refusal + "\")\n"

// unsafeNames refuses before the run, also inside a longer word, because qalc reads 2command as a product.
// The shadows still hold for a name that it misses.
var unsafeNames = regexp.MustCompile(`(?i)command|export|plot`)

// expressionLimit stays below the size that Linux accepts for one argument.
const expressionLimit = 100_000

func checkExpression(text string, line int) error {
	switch {
	case strings.TrimSpace(text) == "":
		return &UsageError{Field: "expression", Detail: "the expression is empty"}
	case len(text) > expressionLimit:
		return &UsageError{Field: "expression", Detail: "the expression is longer than 100 kB"}
	case strings.ContainsFunc(text, func(r rune) bool { return r != '\t' && unicode.IsControl(r) }):
		return &UsageError{Field: "expression", Detail: "the expression holds a line end or a control character"}
	}
	if name := unsafeNames.FindString(text); name != "" {
		return refuse(CodeFunctionRefused, strings.ToLower(name), line)
	}
	return nil
}

type joiner func(full, terse reply, base int) Answer

func (c Client) evaluate(ctx context.Context, call provider.Call, expression string, o Options, join joiner, mode ...string) (Answer, error) {
	if err := checkExpression(expression, 0); err != nil {
		return Answer{}, err
	}
	limit, err := o.timeLimit()
	if err != nil {
		return Answer{}, err
	}
	args, err := o.settings()
	if err != nil {
		return Answer{}, err
	}
	s, err := c.open(ctx, call, time.Duration(limit)*time.Millisecond+spareTime)
	if err != nil {
		return Answer{}, err
	}
	defer s.close()
	prelude, err := s.write("shadows", shadows)
	if err != nil {
		return Answer{}, err
	}
	args = append(append([]string{"-f", prelude, "-m", strconv.Itoa(limit)}, args...), mode...)
	var replies [2]reply
	for i, extra := range [][]string{nil, {"-t"}} {
		output, exit, err := s.run(ctx, append(append(append([]string{}, args...), extra...), "--", expression)...)
		if err != nil {
			return Answer{}, err
		}
		replies[i] = parseReply(output)
		if err := replies[i].check(expression, 0); err != nil {
			return Answer{}, err
		}
		if exit != 0 {
			return Answer{}, drift("exit %d without a message", exit)
		}
	}
	base := 10
	if o.Base != "" {
		base, _ = strconv.Atoi(o.Base)
	}
	answer := join(replies[0], replies[1], base)
	switch {
	case answer.Result != "":
		return answer, nil
	case strings.HasPrefix(strings.TrimSpace(expression), "#"):
		return answer, &UsageError{Field: "expression", Detail: "the expression is only a comment"}
	}
	return answer, drift("no result")
}

// Calculate evaluates one expression.
func (c Client) Calculate(ctx context.Context, call provider.Call, expression string, o Options) (Answer, error) {
	return c.evaluate(ctx, call, expression, o, combine)
}

// Latex evaluates one expression and gives its result as LaTeX.
func (c Client) Latex(ctx context.Context, call provider.Call, expression string, o Options) (Answer, error) {
	return c.evaluate(ctx, call, expression, o, combineLatex, "--latex")
}

// Forms is one number in the four bases of the programming mode.
type Forms struct {
	Answer
	Binary, Octal, Decimal, Hexadecimal string
}

// basesPrecision keeps the decimal form of each whole number below 2^332 exact.
const basesPrecision = "100"

// sameValue compares the decimal form with the hexadecimal one, which qalc does not round.
func sameValue(decimal, hexadecimal string) bool {
	a, readA := new(big.Rat).SetString(decimal)
	b, readB := new(big.Rat).SetString(hexadecimal + "p0")
	return readA && readB && a.Cmp(b) == 0
}

// Bases evaluates one expression in the programming mode, where ^ is an exclusive or.
func (c Client) Bases(ctx context.Context, call provider.Call, expression string, o Options) (Forms, error) {
	input := "10"
	if o.InputBase != "" {
		if _, err := number("base", o.InputBase, 2, 36); err != nil {
			return Forms{}, err
		}
		input = o.InputBase
	}
	answer, err := c.evaluate(ctx, call, expression, Options{TimeLimit: o.TimeLimit, Precision: basesPrecision}, combine, "-p", input)
	if err != nil {
		return Forms{}, err
	}
	parts := strings.Split(answer.Result, " = ")
	if len(parts) != 4 {
		return Forms{}, refuse(CodeNotANumber, expression, 0)
	}
	forms := Forms{Answer: answer, Binary: parts[0], Octal: parts[1], Decimal: parts[2], Hexadecimal: parts[3]}
	if forms.Number = parseNumber(forms.Decimal, 10); forms.Number == nil {
		return Forms{}, refuse(CodeNotANumber, expression, 0)
	}
	// qalc rounds a long decimal form without a word.
	forms.Approximate = forms.Approximate || !sameValue(forms.Decimal, forms.Hexadecimal)
	return forms, nil
}
