package client

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

func (c *Client) Read() (Result, error) {
	return map[string]func() (Result, error){
		"generate":         c.Generate,
		"diceware":         c.Diceware,
		"estimate":         c.Estimate,
		"show":             c.Show,
		"show-totp":        c.ShowTOTP,
		"show-attachments": c.ShowAttachments,
		"merge-preview":    c.MergePreview,
		"ls":               c.Ls,
		"search":           c.Search,
		"db-info":          c.DBInfo,
	}[c.job]()
}
func (c *Client) Generate() (Result, error) { return c.read("generate", "-L", "24") }
func (c *Client) Diceware() (Result, error) { return c.read("diceware", "-W", "5") }
func (c *Client) Estimate() (Result, error) { return c.read("estimate") }
func (c *Client) Show() (Result, error) {
	return c.read("show", "-a", c.args[2], "--", platform.FileArg(c.args[0]), c.args[1])
}

func (c *Client) ShowTOTP() (Result, error) {
	return c.read("show", "-t", "--", platform.FileArg(c.args[0]), c.args[1])
}

func (c *Client) ShowAttachments() (Result, error) {
	return c.read("show", "--show-attachments", "--", platform.FileArg(c.args[0]), c.args[1])
}

func (c *Client) MergePreview() (Result, error) {
	return c.read("merge", "-d", "-s", "--", platform.FileArg(c.args[0]), platform.FileArg(c.args[1]))
}

func (c *Client) Ls() (Result, error) {
	return c.read("ls", "-R", "-f", "--", platform.FileArg(c.args[0]))
}

func (c *Client) Search() (Result, error) {
	return c.read("search", "--", platform.FileArg(c.args[0]), c.args[1])
}

func (c *Client) DBInfo() (Result, error) {
	return c.read("db-info", "--", platform.FileArg(c.args[0]))
}

func (c *Client) read(args ...string) (Result, error) {
	b, err := c.run(c.password, args...)
	if err != nil {
		return Result{}, err
	}
	return parse(c.job, string(b))
}

func parse(job, s string) (Result, error) {
	if !utf8.ValidString(s) || !strings.HasSuffix(s, "\n") || strings.ContainsRune(s, 0) {
		return Result{}, broken
	}
	s = strings.TrimSuffix(s, "\n")
	n := strings.Count(s, "\n") + 1
	switch job {
	case "db-info":
		_, tail, ok := strings.Cut(s, "\nNumber of entries: ")
		number, _, _ := strings.Cut(tail, "\n")
		var err error
		n, err = strconv.Atoi(number)
		if !ok || err != nil || n < 0 || !strings.HasPrefix(s, "UUID: ") {
			return Result{}, broken
		}
	case "show-attachments":
		if strings.HasSuffix(s, "\nNo attachments present.") {
			return Result{}, nil
		}
		const marker = "\nAttachments:\n"
		i := strings.LastIndex(s, marker)
		if i < 0 {
			return Result{}, broken
		}
		s = strings.TrimSpace(s[i+len(marker):])
		n = strings.Count(s, "\n") + 1
		if s == "" {
			n = 0
		}
	case "show-totp":
		n = len(s)
		digits := strings.Trim(s, "0123456789") == ""
		steam := strings.Trim(s, "23456789BCDFGHJKMNPQRTVWXY") == ""
		if n < 1 || n > 10 || (!digits && !steam) {
			return Result{}, broken
		}
	case "merge-preview":
		if !strings.HasSuffix(s, "Database was not modified by merge operation.") {
			return Result{}, broken
		}
		n--
	case "generate":
		n = utf8.RuneCountInString(s)
		if n != 24 || strings.Contains(s, "\n") {
			return Result{}, broken
		}
	case "diceware":
		n = len(strings.Fields(s))
		if n != 5 {
			return Result{}, broken
		}
	case "estimate":
		var entropy, log float64
		if _, err := fmt.Sscanf(s, "Length %d\tEntropy %f\tLog10 %f", &n, &entropy, &log); err != nil || n < 1 || entropy < 0 {
			return Result{}, broken
		}
	case "search":
		if !strings.HasPrefix(s, "/") {
			return Result{}, broken
		}
	case "ls":
		for line := range strings.SplitSeq(s, "\n") {
			if line == "[empty]" || strings.HasSuffix(line, "/[empty]") {
				n--
			}
		}
		if s == "" {
			return Result{}, broken
		}
	}
	return Result{Value: s, Count: n}, nil
}
