package client

import (
	"maps"
	"path/filepath"
	"strconv"
	"strings"
)

type change struct {
	op, key, list, value, priority string
}

func parse(op string, args []string, d calendar) (change, bool) {
	c := change{op: op}
	switch op {
	case "list", "lists", "flush":
		return c, true
	case "new":
		c.list, c.priority, c.value = args[0], args[1], args[2]
	default:
		c.key = args[0]
		if d.files[c.key] == "" {
			return c, false
		}
		switch op {
		case "copy", "move":
			c.list = args[1]
		case "edit":
			c.priority, c.value = args[1], args[2]
		}
	}
	if op == "new" || op == "copy" || op == "move" {
		if !d.lists[c.list] || strings.HasPrefix(c.key, c.list+"/") {
			return c, false
		}
		if op == "move" && d.files[c.list+"/"+filepath.Base(c.key)] != "" {
			return c, false
		}
	}
	if op == "new" || op == "edit" {
		if len(c.priority) != 1 || c.priority < "0" || c.priority > "9" || strings.TrimSpace(c.value) == "" || strings.ContainsAny(c.value, "\x00\r\n") {
			return c, false
		}
	}
	return c, true
}

func (c change) args(t task) []string {
	id := strconv.Itoa(t.ID)
	switch c.op {
	case "new":
		return []string{"new", "--list", c.list, "--priority", c.priority, "--", c.value}
	case "edit":
		return []string{"edit", "--priority", c.priority, "--location", c.value, id}
	case "copy", "move":
		return []string{c.op, "--list", c.list, id}
	case "flush":
		return []string{"flush", "--yes"}
	case "delete":
		return []string{"delete", "--yes", id}
	}
	return []string{c.op, id}
}

func (c change) verify(before, after calendar, old, now map[string]task) bool {
	if !maps.Equal(before.lists, after.lists) {
		return false
	}
	expected := maps.Clone(before.files)
	t := now[c.key]
	switch c.op {
	case "flush":
		for k, r := range old {
			if *r.Completed {
				delete(expected, k)
			}
		}
	case "delete":
		delete(expected, c.key)
	case "move":
		expected[c.list+"/"+filepath.Base(c.key)] = expected[c.key]
		delete(expected, c.key)
	case "new", "copy":
		return c.verifyAddition(before, after, old, now)
	default:
		if !t.valid() || *t.Summary != *old[c.key].Summary {
			return false
		}
		expected[c.key] = after.files[c.key]
		switch c.op {
		case "edit":
			if *t.Location != c.value || strconv.Itoa(*t.Priority) != c.priority {
				return false
			}
		case "done", "cancel":
			status := "COMPLETED"
			if c.op == "cancel" {
				status = "CANCELLED"
			}
			raw := strings.ReplaceAll(after.files[c.key], "\r\n", "\n")
			if !*t.Completed || !strings.Contains(raw, "\nSTATUS:"+status+"\n") {
				return false
			}
		}
	}
	return maps.Equal(expected, after.files)
}

func (c change) verifyAddition(before, after calendar, old, now map[string]task) bool {
	if len(now) != len(old)+1 {
		return false
	}
	for k, v := range before.files {
		if after.files[k] != v {
			return false
		}
	}
	for k, t := range now {
		if _, found := old[k]; found {
			continue
		}
		if t.List != c.list {
			return false
		}
		if c.op == "new" {
			if *t.Summary != c.value || strconv.Itoa(*t.Priority) != c.priority || *t.Completed {
				return false
			}
		} else if *t.Summary != *old[c.key].Summary || *t.Recurring != *old[c.key].Recurring {
			return false
		}
		after.renameAddition(k, c.list)
		return true
	}
	return false
}
