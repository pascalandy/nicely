package client

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// commandOutputLimit bounds what one command of the caller may print.
const commandOutputLimit = 8_000_000

// placeholders are the tokens that fd replaces in a command template.
var placeholders = []string{"{}", "{/}", "{//}", "{.}", "{/.}"}

// Printed is what a command of the caller wrote.
type Printed struct {
	Stdout string
	Stderr string
}

// Plan finds the matches of a command and checks the command, without running it.
// It refuses an incomplete set, so a command never runs on part of the matches.
func (c Client) Plan(ctx context.Context, call provider.Call, q Query, command []string, batch bool, limit int) (Found, error) {
	if err := c.prepare(ctx, call, q); err != nil {
		return Found{}, err
	}
	if err := checkTemplate(command, batch); err != nil {
		return Found{}, err
	}
	found, err := c.Search(ctx, call, q, limit)
	switch {
	case err != nil:
		return Found{}, err
	case found.Truncated:
		return Found{}, &Error{Code: CodeTooManyMatches, Reason: "too_many_matches"}
	case found.NonUTF8 > 0:
		return Found{}, &Error{Code: CodeNameNotUTF8, Reason: "name_not_utf8"}
	}
	for i, value := range found.Values {
		found.Values[i] = entryPath(value)
	}
	// Overlapping search paths can print one path twice.
	found.Values = slices.Compact(found.Values)
	return found, nil
}

func checkTemplate(command []string, batch bool) error {
	if len(command) == 0 || command[0] == "" || slices.Contains(command, ";") {
		return usage("template", strings.Join(command, " "))
	}
	count := 0
	for i, word := range command {
		// fd reads "{{" and "}}" as plain braces.
		plain := strings.NewReplacer("{{", "", "}}", "").Replace(word)
		held := 0
		for _, token := range placeholders {
			held += strings.Count(plain, token)
		}
		if held > 0 && i == 0 {
			if batch {
				return usage("template", word)
			}
			return nil
		}
		count += held
	}
	if batch && count > 1 {
		return usage("template", strings.Join(command, " "))
	}
	if _, err := exec.LookPath(command[0]); err != nil {
		return &Error{Code: CodeCommandNotFound, Reason: "command_not_found", Value: command[0]}
	}
	return nil
}

// Execute runs the command once, through fd -x, for the one entry that path names.
func (c Client) Execute(ctx context.Context, call provider.Call, path string, command []string, timeout time.Duration) (Printed, error) {
	if _, err := os.Lstat(path); err != nil {
		return Printed{}, &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	}
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	one := Query{
		Pattern: name, Paths: []string{dir},
		Switches: []string{"unrestricted", "case-sensitive", "exact"},
		Values:   [][2]string{{"exact-depth", "1"}},
	}
	return c.start(ctx, call, one, "--exec", command, timeout)
}

// ExecuteBatch runs the command once, through fd -X, with every match.
func (c Client) ExecuteBatch(ctx context.Context, call provider.Call, q Query, command []string, timeout time.Duration) (Printed, error) {
	return c.start(ctx, call, q, "--exec-batch", command, timeout)
}

func (c Client) start(ctx context.Context, call provider.Call, q Query, operation string, command []string, timeout time.Duration) (Printed, error) {
	// ";" ends the template, so the words after it stay options of fd.
	program := c.program(q.args(slices.Concat([]string{operation}, command, []string{";"})...), commandOutputLimit)
	program.Timeout = timeout
	ended, err := c.run(ctx, call, program)
	if err != nil {
		return Printed{}, err
	}
	printed := Printed{
		Stdout: strings.ToValidUTF8(string(ended.Stdout), "\uFFFD"),
		Stderr: strings.ToValidUTF8(string(ended.Stderr), "\uFFFD"),
	}
	// The preparation already ran this search, so a failure is one of the command.
	if ended.Exit != 0 {
		return printed, &Error{Code: CodeCommandFailed, Reason: "command_failed", Value: command[0]}
	}
	return printed, nil
}
