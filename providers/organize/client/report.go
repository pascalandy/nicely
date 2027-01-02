package client

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

type event struct {
	Type, Path, Msg, Level string
	Rule                   *int   `json:"rule_nr"`
	Sender                 string `json:"sender"`
	Simulate               *bool
	Success                *int `json:"success_count"`
	Errors                 *int `json:"error_count"`
	Fail                   bool
}

type reportText struct {
	conflict, invalid string
}

type match struct {
	path, conflict string
	step           int
}

func report(text string, sim bool, stage string, rules []rule, msg reportText) (Result, bool) {
	res := Result{Lines: []string{}, Items: []Item{}}
	lines := strings.Split(text, "\n")
	var start event
	if json.Unmarshal([]byte(lines[0]), &start) != nil || start.Fail || start.Type != "START" || start.Simulate == nil || *start.Simulate != sim || start.Level == "error" {
		return res, false
	}
	var current, broken match
	ruleIndex := -1
	valid := true
	blocked := false
	reject := func() {
		valid = false
		blocked = true
		if current.path != "" {
			broken = current
			res.Items = append(res.Items, Item{Path: current.path, Err: msg.invalid})
			res.Lines = append(res.Lines, current.path+": "+msg.invalid)
			res.ErrorCount++
			current = match{}
		}
	}
	for i, line := range lines[1:] {
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || e.Fail {
			reject()
			continue
		}
		if e.Type == "REPORT" {
			if current.path != "" {
				reject()
			}
			return res, valid && i == len(lines)-2 && e.Level != "error" && e.Success != nil && *e.Success == res.Count && e.Errors != nil && *e.Errors == res.ErrorCount
		}
		if e.Type != "MSG" || strings.TrimSpace(e.Path) == "" || strings.TrimSpace(e.Msg) == "" {
			reject()
			continue
		}
		if stage != "" {
			e.Path = publicCopyError(stage, e.Path)
		}
		if e.Rule == nil || *e.Rule < ruleIndex || *e.Rule < 0 || *e.Rule >= len(rules) {
			if current.path == "" {
				current.path = e.Path
			}
			reject()
			continue
		}
		if *e.Rule != ruleIndex && current.path != "" {
			reject()
		}
		if blocked {
			if !broken.independent(e, ruleIndex, rules) {
				continue
			}
			blocked = false
			broken = match{}
		}
		ruleIndex = *e.Rule
		if current.path == "" {
			current.path = e.Path
		}
		if !current.consume(e, rules[ruleIndex], sim, stage, msg.conflict, &res) {
			reject()
		}
	}
	if current.path != "" {
		reject()
	}
	return res, false
}

// A new file is a boundary for a single action. For a chain, wait for
// a later rule and reject events that could still belong to the broken tail.
func (m match) independent(e event, previous int, rules []rule) bool {
	if previous < 0 {
		return true
	}
	if e.Path == m.path || e.Path == m.conflict {
		return false
	}
	steps := rules[previous].Actions
	if *e.Rule == previous {
		return len(steps) == 1 && m.path != ""
	}
	if len(steps) > 1 {
		for _, action := range steps[m.step:] {
			if _, possible := action[e.Sender]; possible || e.Sender == "conflict" {
				return false
			}
		}
	}
	return true
}

func (m *match) consume(e event, r rule, sim bool, stage, warning string, res *Result) bool {
	if m.step >= len(r.Actions) || (m.conflict != "" && m.conflict != e.Path) {
		return false
	}
	if e.Sender == "conflict" && e.Level != "error" {
		m.conflict = e.Path
		if stage == "" || !strings.Contains(e.Msg, filepath.Base(stage)) {
			res.Lines = append(res.Lines, e.Path+": "+e.Msg)
		}
		return true
	}
	if _, ok := r.Actions[m.step][e.Sender]; !ok {
		return false
	}
	if m.conflict != "" && e.Sender == "rename" && e.Level != "error" {
		e.Msg = warning
	}
	m.conflict = ""
	if e.Level == "error" {
		if sim {
			return false
		}
		if stage != "" {
			e.Msg = publicCopyError(stage, e.Msg)
		}
		res.Lines = append(res.Lines, e.Path+": "+e.Msg)
		res.Items = append(res.Items, Item{Path: m.path, Err: e.Msg})
		res.ErrorCount++
		*m = match{}
		return true
	}
	if stage != "" && e.Sender == "copy" {
		rel, ok := stagedCopyDest(stage, e.Msg)
		if !ok {
			return false
		}
		res.copies = append(res.copies, stagedCopy{rel: rel, item: len(res.Items), line: len(res.Lines)})
	} else if stage != "" && strings.Contains(e.Msg, filepath.Base(stage)) {
		return false
	}
	res.Lines = append(res.Lines, e.Path+": "+e.Msg)
	m.step++
	if m.step == len(r.Actions) {
		res.Items = append(res.Items, Item{Path: m.path, Message: e.Msg})
		res.Count++
		*m = match{}
	}
	return true
}
