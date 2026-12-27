// Package client runs todo.sh only against private copies of plain task files.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Actions maps public commands to the built-in action and argument form.
var Actions = map[string]string{
	"add":          "add",
	"add-many":     "addm",
	"add-to":       "addto",
	"list":         "ls",
	"list-all":     "lsa",
	"priorities":   "lsp",
	"contexts":     "lsc",
	"projects":     "lsprj",
	"list-file":    "lf",
	"files":        "files",
	"complete":     "do",
	"prioritize":   "pri",
	"deprioritize": "depri",
	"append":       "append",
	"prepend":      "prepend",
	"replace":      "replace",
	"delete":       "del",
	"remove-term":  "remove",
	"move":         "move",
	"archive":      "archive",
	"deduplicate":  "deduplicate",
	"report":       "report",
}

const programs = "todo.sh awk basename bash cat date dirname env grep ls mv sed sort tail tr"

// Result describes either the selected entries or a new snapshot.
type Result struct {
	Output      string
	Entries     []string
	Count, Done int
}

func fail(c provider.Call, code contract.Code, msg, hint string) (Result, *contract.Outcome) {
	out := provider.Fail(c, code, "todotxtcli."+msg, "todotxtcli."+hint, nil)
	return Result{}, &out
}

func bad(c provider.Call) (Result, *contract.Outcome) {
	return fail(c, contract.UsageInvalid, "bad", "fix")
}

func failed(c provider.Call) (Result, *contract.Outcome) {
	return fail(c, contract.Runtime, "failed", "retry")
}

func occupied(c provider.Call) (Result, *contract.Outcome) {
	return fail(c, "TODOTXTCLI_OCCUPIED", "occupied", "fresh")
}

var word = regexp.MustCompile(`^[@+a-zA-Z0-9_][-@+a-zA-Z0-9_]*$`)

func valid(action string, args []string, data lists) bool {
	for _, s := range args {
		if strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\x00\r") || action != "addm" && strings.Contains(s, "\n") {
			return false
		}
	}
	switch action {
	case "deduplicate":
		_, changed := deduplicated(data["todo.txt"])
		return changed
	case "addm":
		for line := range strings.SplitSeq(args[0], "\n") {
			if strings.TrimSpace(line) == "" {
				return false
			}
		}
		return true
	case "add", "archive", "report", "ls", "lsa", "lsp", "lsc", "lsprj", "files":
		return true
	case "lf", "addto":
		_, ok := data[args[0]]
		return ok
	}
	n, err := strconv.Atoi(args[0])
	lines := strings.Split(data["todo.txt"], "\n")
	if err != nil || n < 1 || strconv.Itoa(n) != args[0] || n >= len(lines) || lines[n-1] == "" {
		return false
	}
	switch action {
	case "do":
		return !strings.HasPrefix(lines[n-1], "x ")
	case "depri":
		return priority.MatchString(lines[n-1])
	case "pri":
		return len(args[1]) == 1 && args[1][0] >= 'A' && args[1][0] <= 'Z' && !strings.HasPrefix(lines[n-1], "("+args[1]+") ")
	case "move":
		_, ok := data[args[1]]
		return ok && args[1] != "todo.txt"
	case "remove":
		return word.MatchString(args[1]) && strings.Contains(lines[n-1], args[1])
	}
	return true
}

// Run prepares both modes against the same snapshot and checks every helper.
func Run(ctx context.Context, c provider.Call, manifest []byte, action string) (Result, *contract.Outcome) {
	data, err := load(c.Args[0])
	if err != nil {
		return bad(c)
	}
	args := c.Args[1:]
	r := Result{}
	if !strings.HasPrefix(action, "l") && action != "files" {
		r.Output, args = args[0], args[1:]
		if err = destination(r.Output); errors.Is(err, fs.ErrExist) {
			return occupied(c)
		} else if err != nil {
			return bad(c)
		}
	}
	if action == "addm" {
		args = []string{strings.TrimSuffix(args[0], "\n")}
	}
	if !valid(action, args, data) {
		return bad(c)
	}
	if term, ok := c.Flags["term"]; ok {
		if !word.MatchString(term) {
			return bad(c)
		}
		args = append(args, term)
	}
	force := action == "del" || action == "remove" || action == "move"
	if force && c.Flags["force"] != "true" {
		return fail(c, contract.ConfirmationRequired, "confirm", "allow")
	}
	prog := wrap.Program{Manifest: manifest, Timeout: 15 * time.Second, Env: cleanEnv()}
	for _, name := range strings.Fields(programs) {
		prog.Name = name
		if _, problem := wrap.Check(ctx, c, prog); problem != nil {
			return Result{}, problem
		}
	}
	if c.Flags["dry-run"] == "true" {
		return r, nil
	}
	dir, err := os.MkdirTemp("", "todotxt-")
	if err != nil {
		return failed(c)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cfg := dir + "/todo.cfg"
	if os.Mkdir(dir+"/actions", 0o700) != nil || data.save(dir) != nil || os.WriteFile(cfg, []byte("export TODO_DIR=\"$HOME\" TODO_ACTIONS_DIR=\"$HOME/actions\"\n"), 0o600) != nil {
		return failed(c)
	}
	prog.Name = "todo.sh"
	prog.Env["HOME"] = dir
	prog.Env["TODOTXT_CFG_FILE"] = cfg
	prog.Args = []string{"-d", cfg, "-p", "-N", "-a", "-T"}
	if force {
		prog.Args = append(prog.Args, "-f")
	}
	op := action
	switch op {
	case "files":
		op = "lf"
	case "remove":
		op = "del"
	}
	prog.Args = append(append(prog.Args, op), args...)
	end, problem := wrap.Exec(ctx, c, prog)
	if problem != nil {
		return Result{}, problem
	}
	if end.Exit != 0 || len(end.Stderr) > 0 {
		return failed(c)
	}
	if r.Output == "" {
		entries, ok := parse(action, string(end.Stdout), data)
		if !ok {
			return failed(c)
		}
		return Result{Entries: entries}, nil
	}
	after, err := load(dir)
	if err != nil || !verified(action, args, data, after) {
		return failed(c)
	}
	r.Count = count(after["todo.txt"])
	r.Done = count(after["done.txt"])
	if err = after.publish(r.Output); errors.Is(err, fs.ErrExist) {
		return occupied(c)
	} else if err != nil {
		return failed(c)
	}
	return r, nil
}

// The upstream shell imports settings before it sources its own configuration.
func cleanEnv() map[string]string {
	env := map[string]string{"LC_ALL": "C"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key != "PATH" && key != "TMPDIR" && key != "LC_ALL" {
			env[key] = ""
		}
	}
	return env
}
