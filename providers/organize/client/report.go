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

func report(text string, sim bool, stage string, rules []rule, warning string) (Result, bool) {
	res := Result{Lines: []string{}, Items: []Item{}}
	lines := strings.Split(text, "\n")
	var ruleIndex, actions int
	var conflictPath string
	for i, line := range lines {
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || e.Fail {
			return res, false
		}
		switch {
		case i == 0:
			if e.Type != "START" || e.Simulate == nil || *e.Simulate != sim || e.Level == "error" {
				return res, false
			}
		case i == len(lines)-1:
			if e.Type != "REPORT" || e.Level == "error" || e.Success == nil || *e.Success < 0 || e.Errors == nil || *e.Errors < 0 {
				return res, false
			}
			if sim && *e.Errors != 0 {
				return res, false
			}
			if res.pendingPath != "" || res.ErrorCount != *e.Errors || res.Count != *e.Success {
				return res, false
			}
			return res, true
		default:
			if e.Type != "MSG" || strings.TrimSpace(e.Path) == "" || strings.TrimSpace(e.Msg) == "" {
				return res, false
			}
			// A conflict is a notice for the following action on the same path.
			// It does not advance the rule or count as a successful match.
			if stage != "" {
				e.Path = publicCopyError(stage, e.Path)
			}
			if res.pendingPath == "" {
				res.pendingPath = e.Path
				if e.Rule == nil {
					return res, false
				}
				ruleIndex = *e.Rule
			}
			if e.Rule == nil || *e.Rule != ruleIndex || ruleIndex < 0 || ruleIndex >= len(rules) ||
				(conflictPath != "" && conflictPath != e.Path) {
				return res, false
			}
			steps := rules[ruleIndex].Actions
			if actions >= len(steps) {
				return res, false
			}
			if e.Sender == "conflict" && e.Level != "error" {
				conflictPath = e.Path
				if stage == "" || !strings.Contains(e.Msg, filepath.Base(stage)) {
					res.Lines = append(res.Lines, e.Path+": "+e.Msg)
				}
				continue
			}
			if _, ok := steps[actions][e.Sender]; !ok {
				return res, false
			}
			if conflictPath != "" && e.Sender == "rename" && e.Level != "error" {
				e.Msg = warning
			}
			conflictPath = ""
			if stage != "" && e.Level == "error" {
				e.Msg = publicCopyError(stage, e.Msg)
			}
			if stage != "" && e.Sender != "copy" && strings.Contains(e.Msg, filepath.Base(stage)) {
				return res, false
			}
			if e.Level == "error" {
				if sim {
					return res, false
				}
				res.Lines = append(res.Lines, e.Path+": "+e.Msg)
				res.Items = append(res.Items, Item{Path: res.pendingPath, Err: e.Msg})
				res.ErrorCount++
				actions = 0
				res.pendingPath = ""
				continue
			}
			if stage != "" && e.Sender == "copy" {
				rel, ok := stagedCopyDest(stage, e.Msg)
				if !ok {
					return res, false
				}
				res.copies = append(res.copies, stagedCopy{rel: rel, item: len(res.Items), line: len(res.Lines)})
			}
			res.Lines = append(res.Lines, e.Path+": "+e.Msg)
			actions++
			if actions == len(steps) {
				res.Items = append(res.Items, Item{Path: res.pendingPath, Message: e.Msg})
				res.Count++
				actions = 0
				res.pendingPath = ""
			}
		}
	}
	return res, false
}
