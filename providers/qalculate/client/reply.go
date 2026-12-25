package client

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// reply is the stdout of one evaluation, with its messages taken apart.
type reply struct {
	text             string
	errors, warnings []string
	// ratesAge is the age of the exchange rates in days, once qalc finds them old.
	ratesAge int
	aborted  bool
}

var oldRates = regexp.MustCompile(`^It has been ([0-9]+) days? since the exchange rates last were updated\.$`)

// question starts the choices that qalc offers for an expression with two readings.
// answered ends them. The answer follows on its line, or on the next one.
var (
	question = regexp.MustCompile(`^(?:The expression is ambiguous\. )?Please select (.*)`)
	answered = regexp.MustCompile(`^(?:Comma interpretation|Dot interpretation|Percentage interpretation|Temperature calculation mode|Sinc function|Parsing mode): `)
)

// settled questions have one usual answer, or their own notice.
var settled = regexp.MustCompile(`^interpretation of (?:comma|percentage)`)

func parseReply(output string) reply {
	var r reply
	var text []string
	asking := false
	for _, line := range lines(output) {
		if asking {
			prompt := answered.FindString(line)
			if prompt == "" {
				continue
			}
			asking, line = false, strings.TrimPrefix(line, prompt)
		}
		line = strings.TrimPrefix(line, ratesQuestion)
		if match := question.FindStringSubmatch(line); match != nil {
			asking = true
			if !settled.MatchString(match[1]) {
				r.warnings = append(r.warnings, ambiguous)
			}
			continue
		}
		message, isWarning := strings.CutPrefix(line, warningPrefix)
		if match := oldRates.FindStringSubmatch(message); match != nil {
			r.ratesAge, _ = strconv.Atoi(match[1])
			continue
		}
		switch {
		case isWarning:
			r.warnings = append(r.warnings, message)
		case strings.HasPrefix(line, errorPrefix):
			r.errors = append(r.errors, strings.TrimPrefix(line, errorPrefix))
		case line == aborted:
			r.aborted = true
		default:
			text = append(text, line)
		}
	}
	r.text = strings.Trim(strings.Join(text, "\n"), "\n")
	return r
}

// Answer is the result of one expression.
type Answer struct {
	Result string
	// Reading shows the expression as qalc read it, with its result. It is empty when qalc prints only the result.
	Reading     string
	Approximate bool
	// Number is nil when the result is no plain number.
	Number   *float64
	Warnings []string
	RatesAge int
}

func (a *Answer) noteComma(expression string) {
	if digitComma.MatchString(expression) {
		a.Warnings = append(a.Warnings, commaNotice)
	}
}

const (
	latexStart   = `\displaystyle `
	equals       = " = "
	approximates = " = approx. "
)

// combine joins the full reply with the terse one, which shows the bare result.
// The terse mode rounds some exact results without a word, and a random function gives it another value.
// So the full reply decides whenever the two differ.
func combine(full, terse reply, base int) Answer {
	a := Answer{Result: terse.text, Warnings: full.warnings, RatesAge: full.ratesAge}
	first, solution, equation := strings.Cut(full.text, "\n")
	switch {
	case !strings.HasSuffix(full.text, terse.text) || terse.text == "" && full.text != "":
		a.Result = solution
		if !equation {
			a.Result = lastPart(first, approximates, equals)
		}
	case !equation:
		// The terse mode can show an exact form before the approximate one.
		if at := strings.LastIndex(terse.text, approximates); at >= 0 {
			a.Result = terse.text[at+len(approximates):]
		}
	}
	if full.text != a.Result {
		a.Reading = full.text
	}
	a.Approximate = a.Approximate || strings.Contains(full.text, "approx. ")
	a.Number = parseNumber(a.Result, base)
	return a
}

// latexBody returns the formula between the dollar signs, or an empty text for another shape.
func latexBody(text string) string {
	body, starts := strings.CutPrefix(text, "$")
	body, ends := strings.CutSuffix(body, "$")
	if !starts || !ends {
		return ""
	}
	return strings.TrimPrefix(body, latexStart)
}

// combineLatex joins the replies of the LaTeX mode by the same rule. The full reply puts the solution of an equation in brackets.
func combineLatex(full, terse reply, _ int) Answer {
	a := Answer{Warnings: full.warnings, RatesAge: full.ratesAge}
	whole, bare := latexBody(full.text), latexBody(terse.text)
	if whole == "" || bare == "" {
		return a
	}
	a.Result, a.Reading = terse.text, full.text
	a.Approximate = strings.Contains(whole, `\approx `) || strings.Contains(whole, "approx. ")
	if strings.HasSuffix(whole, bare) || strings.HasSuffix(whole, `\left(`+bare+`\right)`) {
		return a
	}
	part := lastPart(whole, equals, ` \approx `)
	if strings.Contains(bare, equals) {
		part = strings.TrimSuffix(strings.TrimPrefix(part, `\left(`), `\right)`)
	}
	a.Result = "$" + latexStart + part + "$"
	return a
}

// lastPart returns what follows the last separator outside brackets and quotes.
func lastPart(text string, separators ...string) string {
	depth, start := 0, 0
	var quote rune
	for i, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case strings.ContainsRune("([{", r):
			depth++
		case strings.ContainsRune(")]}", r):
			depth--
		case depth == 0 && r == ' ':
			for _, separator := range separators {
				if strings.HasPrefix(text[i:], separator) {
					start = max(start, i+len(separator))
				}
			}
		}
	}
	return text[start:]
}

var (
	decimal = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?(E-?[0-9]+)?$`)
	digits  = regexp.MustCompile(`^(-?)(?:0x)?([0-9A-Z]+)$`)
)

// parseNumber reads a decimal number, or a whole number in another base.
func parseNumber(text string, base int) *float64 {
	if base == 10 {
		if !decimal.MatchString(text) {
			return nil
		}
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil
		}
		return &n
	}
	if base == 2 {
		text = strings.ReplaceAll(text, " ", "")
	}
	match := digits.FindStringSubmatch(text)
	if match == nil {
		return nil
	}
	whole, err := strconv.ParseInt(match[1]+match[2], base, 54)
	if err != nil {
		return nil
	}
	n := float64(whole)
	return &n
}

// check refuses what a reply reports. qalc prints a result even after an error.
func (r reply) check(subject string, line int) error {
	switch {
	case slices.Contains(r.errors, refusal):
		return refuse(CodeFunctionRefused, subject, line)
	case len(r.errors) > 0:
		return &SubjectError{Code: CodeInvalidExpression, Subject: subject, Detail: strings.TrimSuffix(strings.Join(r.errors, " "), "."), Line: line}
	case r.aborted:
		return timeLimit(subject)
	}
	return nil
}

func timeLimit(subject string) error {
	return &SubjectError{Code: CodeTimeLimit, Subject: subject}
}

func drift(format string, args ...any) error {
	return &RuntimeError{Err: fmt.Errorf(format, args...)}
}

func refuse(code contract.Code, subject string, line int) error {
	return &SubjectError{Code: code, Subject: subject, Line: line}
}
