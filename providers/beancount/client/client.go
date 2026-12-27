// Package client checks local inputs and runs the Beancount programs.
package client

import (
	"context"
	"encoding/json"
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

// Read preserves validation findings even when bean-check exits with status one.
func Read(ctx context.Context, c provider.Call, manifest []byte, job string) (Report, *contract.Outcome) {
	path := c.Args[0]
	p := wrap.Program{Name: "bean-doctor", Manifest: manifest, Input: path, Timeout: 60 * time.Second, Args: []string{job, platform.FileArg(path)}}
	if job == "check" {
		p.Name = "bean-check"
		p.Args = []string{"--no-cache", "--json", platform.FileArg(path)}
	} else if job != "missing-open" {
		if !validSelector(job, c.Args[1]) {
			return Report{}, failure(c, contract.UsageInvalid, "invalid", "hint", c.Args[1])
		}
		p.Args = append(p.Args, c.Args[1])
	}
	if platform.CheckRegularInput(path) != nil {
		return Report{}, failure(c, contract.UsageInvalid, "invalid", "hint", path)
	}
	e, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return Report{}, problem
	}
	if e.Exit != 0 && (job != "check" || e.Exit != 1) {
		o := e.Failed()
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
