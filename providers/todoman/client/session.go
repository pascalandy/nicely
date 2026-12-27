package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type session struct {
	ctx     context.Context
	call    provider.Call
	prog    wrap.Program
	dir     string
	problem *contract.Outcome
}

func (s *session) run(args ...string) []byte {
	if s.problem != nil {
		return nil
	}
	p := s.prog
	p.Args = append([]string{"--config", s.dir + "/config.py", "--porcelain", "--color", "never"}, args...)
	p.Timeout = 15 * time.Second
	end, problem := wrap.Exec(s.ctx, s.call, p)
	if problem != nil {
		s.problem = problem
		return nil
	}
	if end.Exit != 0 || len(end.Stderr) != 0 {
		out := end.Failed()
		s.problem = &out
		return nil
	}
	return end.Stdout
}

type task struct {
	ID                      int
	List, Summary, Location string
	Completed, Recurring    *bool
	Priority                *int
}

func (t task) valid() bool {
	return t.ID > 0 && t.List != "" && t.Completed != nil && t.Recurring != nil && t.Priority != nil
}

// Cache IDs change across invocations. Resolve each against the actual staged file.
func (s *session) read(d calendar) (map[string]task, bool) {
	var rows []task
	if json.Unmarshal(s.run("list", "--status", "ANY"), &rows) != nil || rows == nil || len(rows) != len(d.files) {
		return nil, false
	}
	result := map[string]task{}
	for _, t := range rows {
		if !t.valid() {
			return nil, false
		}
		path := strings.TrimSuffix(string(s.run("path", strconv.Itoa(t.ID))), "\n")
		key, ok := strings.CutPrefix(path, s.dir+"/lists/")
		if !ok || d.files[key] == "" || !strings.HasPrefix(key, t.List+"/") || result[key].ID != 0 {
			return nil, false
		}
		result[key] = t
	}
	return result, true
}

func (s *session) display(op, key string, d calendar, rows map[string]task) ([]string, bool) {
	lines := []string{}
	switch op {
	case "lists":
		if json.Unmarshal(s.run("lists"), &lines) != nil || len(lines) != len(d.lists) {
			return nil, false
		}
		seen := map[string]bool{}
		for _, name := range lines {
			if !d.lists[name] || seen[name] {
				return nil, false
			}
			seen[name] = true
		}
	case "path":
		lines = append(lines, s.call.Args[0]+"/"+key)
	case "show":
		b := s.run("show", strconv.Itoa(rows[key].ID))
		var t task
		if json.Unmarshal(b, &t) != nil || !t.valid() || t.ID != rows[key].ID || t.List != rows[key].List {
			return nil, false
		}
		lines = append(lines, strings.TrimSpace(string(b)))
	default:
		for k, t := range rows {
			lines = append(lines, fmt.Sprintf("%s\t%s", k, t.Summary))
		}
	}
	return lines, true
}
