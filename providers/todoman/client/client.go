// Package client operates on private snapshots with a generated Todoman configuration.
package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result contains either read entries or totals for a published calendar.
type Result struct {
	Output      string
	Entries     []string
	Count, Done int
}

func (s *session) fail(code contract.Code, msg, hint string) (Result, *contract.Outcome) {
	if s.problem != nil {
		return Result{}, s.problem
	}
	out := provider.Fail(s.call, code, "todoman."+msg, "todoman."+hint, nil)
	return Result{}, &out
}

func (s *session) failed() (Result, *contract.Outcome) {
	return s.fail(contract.Runtime, "failed", "retry")
}

func (s *session) bad() (Result, *contract.Outcome) {
	return s.fail(contract.UsageInvalid, "bad", "fix")
}

func (s *session) occupied() (Result, *contract.Outcome) {
	return s.fail("TODOMAN_OCCUPIED", "occupied", "fresh")
}

var recurrence = regexp.MustCompile(`(?im)^RRULE[:;]`)

// Run prepares both modes from the same calendar and publishes only verified changes.
func Run(ctx context.Context, call provider.Call, manifest []byte, op string) (Result, *contract.Outcome) {
	s := session{ctx: ctx, call: call, prog: wrap.Program{Name: "todo", Manifest: manifest, Env: cleanEnv()}}
	if _, problem := wrap.Check(ctx, call, s.prog); problem != nil {
		return Result{}, problem
	}
	input := call.Args[0]
	data, err := load(input)
	if err != nil {
		return s.bad()
	}
	args := call.Args[1:]
	var r Result
	if op != "list" && op != "lists" && op != "show" && op != "path" {
		r.Output, args = args[0], args[1:]
		if err = destinationShape(input, r.Output); err != nil {
			return s.bad()
		}
	}
	c, valid := parse(op, args, data)
	if !valid {
		return s.bad()
	}
	if op == "done" && recurrence.MatchString(data.files[c.key]) {
		return s.fail("TODOMAN_RECURRING", "recurring", "single")
	}
	if op == "delete" || op == "flush" {
		yes, err := s.confirm(c)
		if err != nil {
			return s.failed()
		}
		if !yes {
			return s.fail(contract.ConfirmationRequired, "confirm", "allow")
		}
	}
	if r.Output != "" {
		if err = destinationOccupied(r.Output); errors.Is(err, fs.ErrExist) {
			return s.occupied()
		} else if err != nil {
			return s.bad()
		}
	}
	s.dir, err = os.MkdirTemp("", "todoman-")
	if err != nil {
		return s.failed()
	}
	defer func() { _ = os.RemoveAll(s.dir) }()
	s.prog.Env["HOME"] = s.dir
	root := s.dir + "/lists"
	config := fmt.Sprintf("import glob\npath = glob.escape(%q) + '/*'\ncache_path = %q\n", root, s.dir+"/cache")
	if os.Mkdir(root, 0o700) != nil || data.save(root) != nil || os.WriteFile(s.dir+"/config.py", []byte(config), 0o600) != nil {
		return s.failed()
	}
	rows, ok := s.read(data, true)
	if !ok {
		return s.failed()
	}
	if r.Output == "" {
		r.Entries, ok = s.display(op, c.key, data, rows)
		if !ok {
			return s.failed()
		}
		slices.Sort(r.Entries)
		return r, nil
	}
	if op == "done" && *rows[c.key].Recurring {
		return s.fail("TODOMAN_RECURRING", "recurring", "single")
	}
	if call.Flags["dry-run"] == "true" {
		return r, nil
	}
	return s.transform(r, c, data, rows)
}

func (s *session) transform(r Result, c change, data calendar, rows map[string]task) (Result, *contract.Outcome) {
	s.run(false, c.args(rows[c.key])...)
	if s.problem != nil {
		return s.failed()
	}
	after, err := load(s.dir + "/lists")
	if err != nil {
		return s.failed()
	}
	now, ok := s.read(after, false)
	if !ok || !c.verify(data, after, rows, now) {
		return s.failed()
	}
	r.Count = len(now)
	for _, t := range now {
		if *t.Completed {
			r.Done++
		}
	}
	if err = after.publish(r.Output); errors.Is(err, fs.ErrExist) {
		return s.occupied()
	} else if err != nil {
		return s.failed()
	}
	return r, nil
}
