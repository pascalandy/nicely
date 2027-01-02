package client

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
)

type event struct {
	copyFailure            string
	Type, Path, Msg, Level string
	Rule                   *int   `json:"rule_nr"`
	Sender                 string `json:"sender"`
	Simulate               *bool
	Success                *int `json:"success_count"`
	Errors                 *int `json:"error_count"`
	Fail                   bool
}

type reportContext struct {
	base              string
	conflict, invalid string
}

type match struct {
	path, conflict string
	history        []string
	next           string
	numbered       bool
	step           int
}

func report(text string, sim bool, stage string, rules []rule, msg reportContext) (Result, bool) {
	res := Result{Lines: []string{}, Items: []Item{}}
	lines := strings.Split(text, "\n")
	var start event
	if json.Unmarshal([]byte(lines[0]), &start) != nil || start.Fail || start.Type != "START" || start.Simulate == nil || *start.Simulate != sim || start.Level == "error" {
		return res, false
	}
	var current, broken match
	discarded := brokenPaths{base: msg.base, paths: make(map[string]bool)}
	ruleIndex := -1
	valid := true
	blocked := false
	reject := func() {
		valid = false
		blocked = true
		if current.path != "" {
			broken = current
			discarded.remember(current)
			res.Items = append(res.Items, Item{Path: current.path, Err: msg.invalid})
			res.Lines = append(res.Lines, current.path+": "+msg.invalid)
			res.ErrorCount++
			current = match{}
		}
	}
	for i := 1; i < len(lines); i++ {
		var e event
		if json.Unmarshal([]byte(lines[i]), &e) != nil || e.Fail {
			reject()
			continue
		}
		if e.Type == "REPORT" {
			if current.path != "" {
				reject()
			}
			return res, valid && i == len(lines)-1 && e.Level != "error" && e.Success != nil && *e.Success == res.Count && e.Errors != nil && *e.Errors == res.ErrorCount
		}
		if e.Type != "MSG" || strings.TrimSpace(e.Path) == "" || strings.TrimSpace(e.Msg) == "" {
			reject()
			continue
		}
		// Never turn a staging path into a plausible source by redacting it.
		if e.Path != filepath.Clean(e.Path) || (stage != "" && strings.Contains(e.Path, filepath.Base(stage))) {
			reject()
			continue
		}
		if discarded.fragment(e) {
			continue
		}
		if current.path != "" && e.Rule != nil && *e.Rule != ruleIndex {
			reject()
			if discarded.fragment(e) {
				continue
			}
		}
		if e.Rule == nil || *e.Rule < ruleIndex || *e.Rule < 0 || *e.Rule >= len(rules) || len(rules[*e.Rule].Actions) == 0 {
			if current.path == "" {
				current.path = e.Path
			}
			reject()
			continue
		}
		if blocked {
			if !broken.independent(e, ruleIndex, rules, msg.base) {
				continue
			}
			blocked = false
			broken = match{}
		}
		ruleIndex = *e.Rule
		if current.path == "" {
			if !sourceInRule(e.Path, rules[ruleIndex]) {
				reject()
				continue
			}
			current.path = e.Path
		}
		// Organize announces a copy before doing the I/O. An immediate
		// error for that attempt replaces the announcement, not another rule.
		if !sim && e.Sender == "copy" && e.Level == "info" && i+1 < len(lines) {
			var next event
			if json.Unmarshal([]byte(lines[i+1]), &next) == nil && !next.Fail && next.Type == "MSG" && next.Level == "error" &&
				next.Sender == e.Sender && next.Path == e.Path && next.Rule != nil && *next.Rule == ruleIndex && strings.TrimSpace(next.Msg) != "" {
				e.copyFailure = next.Msg
				i++
			}
		}
		if !current.consume(e, rules[ruleIndex], sim, stage, msg, &res) {
			reject()
			discarded.fragment(e)
		}
	}
	if current.path != "" {
		reject()
	}
	return res, false
}

// A new file is a boundary for a single action. For a chain, wait for
// a later rule and reject events that could still belong to the broken tail.
func (m match) independent(e event, previous int, rules []rule, base string) bool {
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
	// A later rule can use the same verb on an unrelated file. Compare
	// the source with the interrupted action's input, including absolute moves.
	if m.next != "" {
		candidate := e.Path
		if filepath.IsAbs(m.next) && !filepath.IsAbs(candidate) {
			candidate = filepath.Join(base, candidate)
		}
		return !m.follows(candidate)
	}
	if len(steps) > 1 {
		// A conflict belongs to the next action. Apply the same recovery
		// decision to the notice and the action it qualifies.
		sender := e.Sender
		if sender == "conflict" {
			for name := range rules[*e.Rule].Actions[0] {
				sender = name
			}
		}
		for _, action := range steps[m.step:] {
			if _, possible := action[sender]; possible {
				return false
			}
		}
	}
	return true
}

func (m *match) consume(e event, r rule, sim bool, stage string, ctx reportContext, res *Result) bool {
	if m.step >= len(r.Actions) || (m.conflict != "" && m.conflict != e.Path) {
		return false
	}
	if m.next != "" && !m.follows(e.Path) {
		return false
	}
	step := r.Actions[m.step]
	if e.Sender == "conflict" && e.Level != "error" {
		if e.Msg == "Same resource: Skipped." {
			if m.conflict == "" || step["rename"] != filepath.Base(e.Path) {
				return false
			}
			m.conflict = ""
			m.next = e.Path
			m.numbered = false
			m.advance(e, r, res)
			return true
		}
		if m.conflict != "" || !matchesConflict(e, step, ctx.base, stage, res.copies) {
			return false
		}
		m.conflict = e.Path
		if stage == "" || !strings.Contains(e.Msg, filepath.Base(stage)) {
			res.Lines = append(res.Lines, e.Path+": "+e.Msg)
		}
		return true
	}
	if _, ok := step[e.Sender]; !ok {
		return false
	}
	if e.copyFailure != "" {
		if _, ok := destination(e, step[e.Sender], ctx.base, stage, m.conflict != "", res.copies); !ok {
			return false
		}
		e.Level, e.Msg = "error", e.copyFailure
	}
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
	collided := m.conflict != ""
	m.conflict = ""
	target, ok := destination(e, step[e.Sender], ctx.base, stage, collided, res.copies)
	if !ok {
		return false
	}
	m.next = target
	m.numbered = e.Sender == "rename" && collided
	if m.numbered {
		e.Msg = ctx.conflict
	}
	if stage != "" && e.Sender == "copy" {
		res.copies = append(res.copies, stagedCopy{rel: target, item: len(res.Items), line: len(res.Lines)})
	}
	m.advance(e, r, res)
	return true
}

func (m *match) advance(e event, r rule, res *Result) {
	res.Lines = append(res.Lines, e.Path+": "+e.Msg)
	m.history = append(m.history, e.Path)
	m.step++
	if m.step == len(r.Actions) {
		res.Items = append(res.Items, Item{Path: m.path, Message: e.Msg})
		res.Count++
		*m = match{}
	}
}

// A rename conflict reports the requested name. Check the observed next
// path against the numbering format without choosing a counter ourselves.
func (m match) follows(path string) bool {
	if !m.numbered {
		return path == m.next
	}
	ext := filepath.Ext(m.next)
	if ext == filepath.Base(m.next) {
		ext = ""
	}
	counter, ok := strings.CutPrefix(path, strings.TrimSuffix(m.next, ext)+" ")
	if !ok {
		return false
	}
	counter, ok = strings.CutSuffix(counter, ext)
	n, err := strconv.Atoi(counter)
	return ok && err == nil && n >= 2 && strconv.Itoa(n) == counter
}
