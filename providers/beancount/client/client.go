// Package client checks local inputs and runs the Beancount programs.
package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Diagnostic identifies one error reported by bean-check.
type Diagnostic struct {
	Message  string `json:"message"`
	Filename string `json:"filename"`
	Line     int    `json:"lineno"`
}

// Report contains either diagnostics or the original doctor text.
type Report struct {
	Diagnostics []Diagnostic
	Text        string
}

func programEnv() map[string]string {
	return map[string]string{
		"LC_ALL":                        "C",
		"BEANCOUNT_DISABLE_LOAD_CACHE":  "1",
		"BEANCOUNT_LOAD_CACHE_FILENAME": "",
	}
}

func failure(c provider.Call, code contract.Code, key, hint, path string) *contract.Outcome {
	o := provider.Fail(c, code, "beancount."+key, "beancount."+hint, map[string]any{"Path": provider.Display(path)})
	return &o
}

var tag = regexp.MustCompile(`^[#^][A-Za-z0-9_./:-]+$`)

func line(s string) int {
	n, err := strconv.ParseUint(s, 10, 31)
	if err != nil {
		return 0
	}
	return int(n)
}

func validSelector(job, s string) bool {
	switch job {
	case "context":
		return line(s) > 0
	case "linked":
		return line(s) > 0 || tag.MatchString(s)
	case "region":
		a, b, _ := strings.Cut(s, ":")
		return line(a) > 0 && line(b) >= line(a)
	}
	return false
}

func containsLine(path, selector string) bool {
	if tag.MatchString(selector) {
		return true
	}
	_, end, region := strings.Cut(selector, ":")
	if !region {
		end = selector
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	for n := line(end); n > 1; n-- {
		_, err := r.ReadSlice('\n')
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice('\n')
		}
		if err != nil {
			return false
		}
	}
	_, err = r.Peek(1)
	return err == nil
}

// bean-check 3.2.3 does not identify error classes in JSON. Allow only
// known accounting findings so a loader or parser error cannot go unnoticed.
func reportable(ds []Diagnostic) bool {
	for _, d := range ds {
		if !strings.HasPrefix(d.Message, "Invalid reference to unknown account '") &&
			!strings.HasPrefix(d.Message, "Transaction does not balance: ") &&
			!strings.HasPrefix(d.Message, "Balance failed for ") {
			return false
		}
	}
	return true
}

// Read preserves validation findings even when bean-check exits with status one.
func Read(ctx context.Context, c provider.Call, manifest []byte, job string) (Report, *contract.Outcome) {
	path := c.Args[0]
	p := wrap.Program{
		Name:     "bean-doctor",
		Manifest: manifest,
		Input:    path,
		Env:      programEnv(),
		Timeout:  60 * time.Second,
		Args:     []string{job, platform.FileArg(path)},
	}
	if platform.CheckRegularInput(path) != nil {
		return Report{}, failure(c, contract.UsageInvalid, "invalid", "hint", path)
	}
	if job == "directories" {
		for _, dir := range c.Args[1:] {
			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				return Report{}, failure(c, contract.UsageInvalid, "bad-directory", "directory-hint", dir)
			}
			p.Args = append(p.Args, platform.FileArg(dir))
		}
	} else if job != "check" && job != "missing-open" {
		if !validSelector(job, c.Args[1]) || !containsLine(path, c.Args[1]) {
			return Report{}, failure(c, contract.UsageInvalid, "invalid", "hint", c.Args[1])
		}
		p.Args = append(p.Args, c.Args[1])
	}
	check := p
	check.Name = "bean-check"
	check.Args = []string{"--no-cache", "--json", platform.FileArg(path)}
	if job != "check" {
		if _, problem := wrap.Check(ctx, c, check); problem != nil {
			return Report{}, problem
		}
		if _, problem := wrap.Check(ctx, c, p); problem != nil {
			return Report{}, problem
		}
	}
	result, problem := run(ctx, c, check, "check")
	if job == "check" || problem != nil {
		return result, problem
	}
	if !reportable(result.Diagnostics) {
		return Report{}, failure(c, contract.UsageInvalid, "incomplete", "inspect", path)
	}
	return run(ctx, c, p, job)
}

func run(ctx context.Context, c provider.Call, p wrap.Program, job string) (Report, *contract.Outcome) {
	e, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return Report{}, problem
	}
	if e.Exit != 0 && (job != "check" || e.Exit != 1) {
		o := e.Failed()
		return Report{}, &o
	}
	if e.Exit == 0 && len(e.Stderr) > 0 {
		o := e.Malformed()
		return Report{}, &o
	}
	if utf8.Valid(e.Stdout) {
		if job == "check" {
			if d, ok := diagnostics(e); ok {
				return Report{Diagnostics: d}, nil
			}
		} else if text := string(e.Stdout); validReport(job, text) {
			return Report{Text: text}, nil
		}
	}
	o := e.Malformed()
	return Report{}, &o
}

func diagnostics(e wrap.Ended) ([]Diagnostic, bool) {
	var result struct {
		Errors []struct {
			Message, Filename string
			Lineno            *int
		}
	}
	if json.Unmarshal(e.Stdout, &result) != nil || result.Errors == nil || (e.Exit == 0) != (len(result.Errors) == 0) {
		return nil, false
	}
	d := make([]Diagnostic, 0, len(result.Errors))
	for _, v := range result.Errors {
		if v.Message == "" || v.Filename == "" || v.Lineno == nil || *v.Lineno < 0 {
			return nil, false
		}
		d = append(d, Diagnostic{v.Message, v.Filename, *v.Lineno})
	}
	return d, true
}

// Report markers come from sources/trial.txt. An empty missing-open report is valid.
func validReport(job, text string) bool {
	if text != "" && !strings.HasSuffix(text, "\n") {
		return false
	}
	switch job {
	case "context":
		return strings.HasPrefix(text, "** Transaction Id") && strings.Contains(text, "** Balances after transaction")
	case "directories":
		// bean-doctor reports unknown accounts on stdout and exits zero (sources/directories.txt).
		for l := range strings.Lines(text) {
			if !strings.HasPrefix(l, "ERROR: Invalid directory '") || !strings.Contains(l, "': no corresponding account '") || !strings.HasSuffix(l, "'\n") {
				return false
			}
		}
		return true
	case "missing-open":
		for l := range strings.Lines(text) {
			f := strings.Fields(l)
			if len(f) < 3 || f[1] != "open" {
				return false
			}
			if _, err := time.Parse(time.DateOnly, f[0]); err != nil {
				return false
			}
		}
		return true
	default:
		_, last, ok := strings.Cut(text, "\nNet Income: ")
		return ok && strings.HasSuffix(last, ")\n")
	}
}
