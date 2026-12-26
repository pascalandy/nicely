package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "mlr"
	// runLimit stops an expression that never ends.
	runLimit = 10 * time.Minute
	// AnswerLimit bounds the records of one answer, in bytes.
	AnswerLimit = 1_000_000
)

// Client runs Miller through sdk/wrap and sdk/platform.
type Client struct{ Manifest []byte }

func (c Client) program(args []string, input string, stdout io.Writer) wrap.Program {
	return wrap.Program{
		Name: program, Args: args, Manifest: c.Manifest, Timeout: runLimit, Stdout: stdout, Input: input,
		// A personal .mlrrc or color setting would change the result. MLR_NO_SHELL stops system and exec.
		Env: map[string]string{"MLRRC": "__none__", "MLR_NO_COLOR": "1", "MLR_ALWAYS_COLOR": "", "MLR_KEY_COLOR": "", "MLR_VALUE_COLOR": "", "MLR_NO_SHELL": "1", "MLR_ERRORS_JSON": ""},
	}
}

func (c Client) exec(ctx context.Context, call provider.Call, p wrap.Program) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return ended, &WrapError{*problem}
	}
	return ended, nil
}

// plan is a checked call. args gives the words of mlr, for the path of a file or folder that mlr writes itself.
type plan struct {
	Request
	from, to string
	words    words
}

// refuse gives the reason why no work starts. A missing or old mlr comes before any other reason.
// A call that goes on needs no such check, because wrap checks mlr before each run.
func (c Client) refuse(ctx context.Context, call provider.Call, reason error) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil, "", nil)); problem != nil {
		return &WrapError{*problem}
	}
	return reason
}

// prepare checks each file and the options. A run and its dry run share it.
func (c Client) prepare(ctx context.Context, call provider.Call, r Request) (plan, error) {
	p, err := c.resolve(ctx, call, r)
	if err != nil {
		return p, c.refuse(ctx, call, err)
	}
	return p, nil
}

func (c Client) resolve(ctx context.Context, call provider.Call, r Request) (plan, error) {
	p := plan{Request: r}
	for i, path := range r.files() {
		compression := ""
		if i < len(r.Inputs) {
			compression = r.Flags["decompress"]
		}
		if err := checkFile(path, compression); err != nil {
			return p, err
		}
	}
	var err error
	if p.words, err = r.options(); err != nil {
		return p, err
	}
	if r.Verb.Aux {
		return p, checkTool(r)
	}
	if p.from, p.to, err = r.formats(); err != nil {
		return p, err
	}
	if err := p.checkSeparators(); err != nil {
		return p, err
	}
	if left := r.Flags["left"]; left != "" {
		name := r.Flags["left-format"]
		if name == "" {
			name = format(left)
		}
		if name != "" {
			p.words.verb = append(p.words.verb, formatOption("i", name)...)
		}
	}
	if c := r.Flags["decompress"]; c != "" {
		p.words.main = append(p.words.main, compressions[c].option)
	}
	for i, path := range r.files() {
		from, compression := p.from, r.Flags["decompress"]
		if i >= len(r.Inputs) {
			from, compression = format(path), ""
			if own := r.Flags["left-format"]; own != "" && path == r.Flags["left"] {
				from = own
			}
		}
		if from == "json" || from == "jsonl" {
			if err := checkKeys(path, compression); err != nil {
				return p, err
			}
		}
	}
	switch r.Verb.Name {
	case "put", "filter":
		if err := c.checkExpression(ctx, call, r); err != nil {
			return p, err
		}
		p.words.verb = append(p.words.verb, "-e", expression(r.Args[0]))
	case "grep", "gsub", "sub", "ssub":
		for _, arg := range r.Args {
			p.words.last = append(p.words.last, hyphen(arg))
		}
	}
	return p, nil
}

func checkTool(r Request) error {
	switch r.Verb.Name {
	case "termcvt":
		return checkLastLine(r.Inputs[0], r.Flags["mode"])
	case "unhex":
		return checkHex(r.Inputs[0])
	}
	return nil
}

// args builds the call. Each path comes before the verb, so no path can end the verb.
func (p plan) args(to string, own []string) []string {
	if p.Verb.Aux {
		args := append([]string{p.Verb.Name}, p.words.verb...)
		if p.Verb.Name == "lecat" {
			args = append(args, "--mono")
		}
		return append(args, fileArg(p.Inputs[0]))
	}
	args := slices.Concat([]string{"--norc", "-M", "--no-shell", "-x"}, formatOption("i", p.from), formatOption("o", to), p.words.main)
	if len(p.Inputs) == 0 {
		args = append(args, "-n")
	}
	for _, path := range p.Inputs {
		args = append(args, "--from", fileArg(path))
	}
	if own != nil && nested(p.from) != nested(p.to) {
		// tee and split write nested values as text in a flat format, unlike the main output.
		verb := "flatten"
		if nested(p.to) {
			verb = "unflatten"
		}
		args = append(args, verb, "then")
	}
	return append(args, p.keepText(to, own, slices.Concat([]string{p.Verb.Name}, p.words.verb, own, p.words.last))...)
}

// expression keeps mlr from reading an expression such as -ab as options.
func expression(text string) string {
	if strings.HasPrefix(text, "-") {
		return " " + text
	}
	return text
}

func (p plan) input() string {
	if len(p.Inputs) == 0 {
		return ""
	}
	return p.Inputs[0]
}

// ended maps the end of a call. Miller writes on stderr only when something is wrong.
func (p plan) ended(end wrap.Ended) error {
	if end.Exit == 0 && len(bytes.TrimSpace(end.Stderr)) == 0 {
		return nil
	}
	return failure(p.Verb.Name, p.files(), end.Stderr)
}

// effects matches the statements that act outside the records, in the syntax tree that mlr prints.
// sources/miller-experiments.txt holds the tree of each one.
var effects = regexp.MustCompile(`"(system|exec)" \[tt:non_sigil_name\]|\[nt:(?:(Tee|Print|Printn|Eprint|Eprintn|Dump|Edump)Statement|(Redirect)(?:Write|Append|Pipe))\]`)

// checkExpression parses the expression without a record, and refuses one that writes files, prints, or runs programs.
func (c Client) checkExpression(ctx context.Context, call provider.Call, r Request) error {
	end, err := c.exec(ctx, call, c.program([]string{"--norc", "-M", "--no-shell", "-n", r.Verb.Name, "-X", "-v", "-e", expression(r.Args[0])}, "", nil))
	if err != nil {
		return err
	}
	// mlr 6.25.0 exits 0 after a syntax error with -X, so its stderr decides.
	if end.Exit != 0 || len(end.Stderr) > 0 {
		reason := detail(string(end.Stderr))
		if reason == "" {
			reason = "it does not parse"
		}
		return &Error{Code: CodeInvalidExpression, Detail: reason}
	}
	_, tree, found := strings.Cut(string(end.Stdout), "\nAST:\n")
	if !found {
		return drift("mlr printed no syntax tree")
	}
	if m := effects.FindStringSubmatch(tree); m != nil {
		return &Error{Code: CodeUnsafeExpression, Detail: strings.ToLower(m[1] + m[2] + m[3])}
	}
	return nil
}

// bounded keeps an answer up to its limit, then stops the program.
// It hides its buffer, because io.Copy would fill an embedded one past the limit.
type bounded struct {
	kept bytes.Buffer
	over bool
	stop func()
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.over || b.kept.Len()+len(p) > AnswerLimit {
		b.over = true
		b.stop()
		return len(p), nil
	}
	return b.kept.Write(p)
}

// answer runs a call and returns its stdout, within the limit of an answer.
func (c Client) answer(ctx context.Context, call provider.Call, p plan, own []string) ([]byte, error) {
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	out := &bounded{stop: cancel}
	end, err := c.exec(work, call, c.program(p.args("jsonl", own), p.input(), out))
	if out.over && ctx.Err() == nil {
		return nil, &Error{Code: CodeAnswerTooLarge}
	}
	if err != nil {
		return nil, err
	}
	if err := p.ended(end); err != nil {
		return nil, err
	}
	return out.kept.Bytes(), validText(out.kept.Bytes())
}

// records decodes JSON Lines, and keeps each number as Miller wrote it.
func records(lines []byte) ([]json.RawMessage, error) {
	all := []json.RawMessage{}
	_, err := readRecords(bytes.NewReader(lines), func(v json.RawMessage) { all = append(all, v) })
	return all, err
}

func readRecords(r io.Reader, each func(json.RawMessage)) (int, error) {
	dec := json.NewDecoder(r)
	for n := 0; ; n++ {
		var v json.RawMessage
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil || v[0] != '{' {
			return n, drift("a record of mlr is not a JSON object")
		}
		if err := validText(v); err != nil {
			return n, err
		}
		each(v)
	}
}

func validText(text []byte) error {
	if !utf8.Valid(text) {
		return &Error{Code: CodeNotUTF8}
	}
	return nil
}

// Line returns text of a file as one safe line for a terminal.
func Line(text string) string {
	var b strings.Builder
	for _, c := range text {
		if strconv.IsGraphic(c) {
			b.WriteRune(c)
			continue
		}
		b.WriteString(strings.Trim(strconv.QuoteToASCII(string(c)), `"`))
	}
	return b.String()
}
