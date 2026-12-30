// Package client runs local hledger reports on standalone journals.
package client

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const Invalid contract.Code = "HLEDGER_INVALID_INPUT"

const Conflict contract.Code = "HLEDGER_OUTPUT_CONFLICT"

type Result struct {
	content   []byte
	Report    string
	Size      int64
	Overwrite bool
	Code      contract.Code
	Failure   *contract.Outcome
}
type Client struct{ Manifest []byte }

func (c Client) Run(ctx context.Context, call provider.Call, force bool) Result {
	job := strings.TrimPrefix(call.Path, "hledger ")
	op := operations[job]
	a := call.Args
	if len(a) != op.arity || len(a) == 0 {
		return Result{Code: Invalid}
	}
	prog := wrap.Program{Name: "hledger", Manifest: c.Manifest, Timeout: 60 * time.Second, Env: map[string]string{"LC_ALL": "C.UTF-8", "LEDGER_FILE": "", "HLEDGER_CONFIG": "", "PAGER": "cat"}}
	if _, fail := wrap.Check(ctx, call, prog); fail != nil {
		return Result{Failure: fail}
	}
	if job == "import" || job == "catchup" || job == "new" {
		return batch(ctx, call, prog, job, force)
	}
	if !journal(a[0]) || (job == "diff" && !journal(a[1])) {
		return Result{Code: Invalid}
	}
	args := arguments(job, op, a)
	if args == nil {
		return Result{Code: Invalid}
	}
	prog.Args = args
	return execute(ctx, call, prog)
}

// A journal include could open another input outside the checked set.
func journal(path string) bool {
	_, ok := readJournal(path)
	return ok
}

func readJournal(path string) ([]byte, bool) {
	if path == "-" || platform.CheckRegularInput(path) != nil {
		return nil, false
	}
	b, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
		return nil, false
	}
	text := strings.TrimPrefix(string(b), "\ufeff")
	// hledger accepts CR, LF and CRLF. Keep the original bytes for import.
	for line := range strings.Lines(strings.ReplaceAll(text, "\r", "\n")) {
		rest, directive := strings.CutPrefix(strings.TrimPrefix(line, "!"), "include")
		first, _ := utf8.DecodeRuneInString(rest)
		if directive && unicode.IsSpace(first) {
			return nil, false
		}
	}
	return b, true
}

func base(cmd, path string) []string {
	return []string{cmd, "--no-conf", "--color=no", "--pager=no", "-f", "journal:" + platform.FileArg(path)}
}

func arguments(job string, op operation, a []string) []string {
	args := base(op.name, a[0])
	if op.flag != "" && !strings.HasPrefix(job, "match-") {
		args = append(args, op.flag)
	}
	switch job {
	case "aregister", "related", "diff":
		if job == "diff" {
			args = append(args, "-f", "journal:"+platform.FileArg(a[1]))
		}
		account := a[len(a)-1]
		if account == "" || strings.HasPrefix(account, "-") || strings.HasPrefix(account, "@") {
			return nil
		}
		args = append(args, account)
	case "roi", "cashflows":
		args = append(args, "--investment="+a[1], "--profit-loss="+a[2])
	case "rewrite", "patch":
		args = append(args, "--add-posting="+a[1])
	case "match-posting", "match-transaction":
		args = append(args, "--match="+a[1])
	case "run":
		for name := range strings.SplitSeq(a[1], ",") {
			sub, ok := operations[name]
			if !ok || sub.arity != 1 || (sub.flag != "" && name != "close") {
				return nil
			}
			args = append(args, "--", sub.name)
		}
	}
	return args
}

func execute(ctx context.Context, call provider.Call, p wrap.Program) Result {
	ended, fail := wrap.Exec(ctx, call, p)
	if fail != nil {
		return Result{Failure: fail}
	}
	if ended.Exit != 0 {
		if ended.Exit == 1 && inputDiagnostic(string(ended.Stderr)) {
			return Result{Code: Invalid}
		}
		return Result{Code: contract.Runtime}
	}
	if p.Args[0] == "import" && strings.HasPrefix(string(ended.Stderr), "no new transactions found in ") {
		return Result{Code: Invalid}
	}
	s := string(ended.Stdout)
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) || (s != "" && !strings.HasSuffix(s, "\n")) || (p.Args[0] == "check" && s != "") {
		return Result{Code: contract.Runtime}
	}
	return Result{Report: s}
}

// See sources/diagnostics for hledger 1.52.4 input errors.
func inputDiagnostic(s string) bool {
	rest, ok := strings.CutPrefix(s, "hledger: Error: ")
	if !ok {
		return false
	}
	for line := range strings.Lines(rest) {
		switch {
		case strings.HasPrefix(line, "unexpected "), strings.HasPrefix(line, "This is not a valid date,"),
			strings.HasPrefix(line, "This regular expression is invalid or unsupported,"),
			strings.HasPrefix(line, "Balance assertion failed in "),
			strings.HasPrefix(line, "aregister needs an ACCTPAT argument to select an account,"),
			strings.HasPrefix(line, "No relevant transactions found. Check your investments query"),
			strings.HasPrefix(line, "Need some transactions classed as investment and not pnl,"),
			strings.HasSuffix(strings.TrimSpace(line), "transaction is unbalanced."):
			return true
		}
	}
	return false
}
