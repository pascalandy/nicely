package client

import (
	"path/filepath"
	"strconv"
	"strings"
)

type reportContext struct {
	entries           pathEntries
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
	if !readEvent(lines[0], &start) || start.Fail || start.Type != "START" || start.Simulate == nil || *start.Simulate != sim || start.Level == "error" {
		return res, false
	}
	if stage != "" {
		msg.entries = make(pathEntries)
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
		if !readEvent(lines[i], &e) || e.Fail {
			reject()
			continue
		}
		if e.Type == "REPORT" {
			if current.path != "" {
				reject()
			}
			return res, valid && i == len(lines)-1 && e.Level != "error" && e.Success != nil && *e.Success == res.Count && e.Errors != nil && *e.Errors == res.ErrorCount
		}
		if e.Type != "MSG" || e.Path == "" {
			reject()
			continue
		}
		// Never turn a staging path into a plausible source by redacting it.
		if e.Path != filepath.Clean(e.Path) || (stage != "" && strings.Contains(e.Path, filepath.Base(stage))) {
			reject()
			continue
		}
		// A verified action on a new source can reuse an intermediate
		// name from a broken chain. Only accept its own continuation.
		followsCurrent := current.step > 0 && e.Rule != nil && *e.Rule == ruleIndex && current.follows(e.Path)
		if !followsCurrent && discarded.fragment(e) {
			continue
		}
		// A missing or inconsistent continuation must not consume the
		// first event of the next file under the same rule.
		if current.path != "" && e.Rule != nil && (*e.Rule != ruleIndex ||
			(!followsCurrent && current.conflict != e.Path && startsMatch(e, rules[ruleIndex], msg.base))) {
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
				if filepath.IsLocal(e.Path) {
					current.path = e.Path
				}
				reject()
				continue
			}
			current.path = e.Path
		}
		// Organize announces an action before doing the I/O. An immediate
		// error for that attempt replaces the announcement, not another rule.
		if !sim && (e.Sender == "rename" || e.Sender == "move" || e.Sender == "copy") && e.Level == "info" && i+1 < len(lines) {
			var next event
			if readEvent(lines[i+1], &next) && !next.Fail && next.Type == "MSG" && next.Level == "error" &&
				next.Sender == e.Sender && next.Path == e.Path && next.Rule != nil && *next.Rule == ruleIndex {
				if strings.TrimSpace(next.Msg) == "" {
					valid = false
					next.Msg = msg.invalid
				}
				e.actionFailure = &next.Msg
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

// A chain may restart only at a valid first action on a fresh source.
// The caller has already excluded paths from broken chains.
func startsMatch(e event, r rule, base string) bool {
	if !sourceInRule(e.Path, r) || e.Level == "error" || len(r.Actions) == 0 {
		return false
	}
	first := r.Actions[0]
	if e.Sender == "conflict" {
		return matchesConflict(e, first, base, "", r.workingEntries())
	}
	target, ok := first[e.Sender]
	if !ok {
		return false
	}
	_, ok = destination(e, target, base, "", false, r.workingEntries())
	return ok
}

func (m match) independent(e event, previous int, rules []rule, base string) bool {
	if previous < 0 {
		return true
	}
	if e.Path == m.path || e.Path == m.conflict {
		return false
	}
	steps := rules[previous].Actions
	if *e.Rule == previous {
		return m.path != "" && (len(steps) == 1 || startsMatch(e, rules[previous], base))
	}
	// brokenPaths already excluded the observed continuation. A different
	// source can legitimately share the same action or numbered stem.
	if m.next != "" {
		return true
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
	entries := r.workingEntries()
	if stage != "" && step["copy"] != "" {
		entries = ctx.entries
	}
	// Keep the validated source when a message is empty. Quarantine the
	// expected rename continuation without treating it as a completed action.
	if strings.TrimSpace(e.Msg) == "" {
		if name, ok := step["rename"]; ok && e.Sender == "rename" {
			m.next = filepath.Join(filepath.Dir(e.Path), name)
			m.numbered = m.conflict != ""
		}
		return false
	}
	if e.Sender == "conflict" && e.Level != "error" {
		if e.Msg == "Same resource: Skipped." {
			if m.conflict == "" || !sameResource(e.Path, step, ctx.base, sim, entries) {
				return false
			}
			m.conflict = ""
			m.next = e.Path
			m.numbered = false
			m.advance(e, r, res)
			return true
		}
		if m.conflict != "" || !matchesConflict(e, step, ctx.base, stage, entries) {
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
	// An existing source copied to itself must have the conflict/skip
	// pair. A simulated rename or move can introduce a virtual path.
	if sim && e.Sender == "copy" && sameResource(e.Path, step, ctx.base, true, entries) &&
		(m.step == 0 || m.conflict != "" || m.path == e.Path) {
		return false
	}
	if e.actionFailure != nil {
		target, ok := destination(e, step[e.Sender], ctx.base, stage, m.conflict != "", entries)
		if !ok {
			return false
		}
		if e.Sender == "move" || e.Sender == "copy" {
			base := ctx.base
			if e.Sender == "copy" && stage != "" {
				base = stage
			}
			rel := relativeName(base, target)
			entries.observeParents(base, rel)
			if e.Sender == "move" {
				r.paths.failedMove(rel)
			}
		}
		e.Level, e.Msg = "error", *e.actionFailure
	}
	if e.Level == "error" {
		if sim {
			return false
		}
		// Creating the destination directories can fail before Organize
		// announces the move. Only record parents that actually exist.
		if e.Sender == "move" && e.actionFailure == nil {
			entries.observeParents(ctx.base, filepath.Clean(step["move"]))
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
	target, ok := destination(e, step[e.Sender], ctx.base, stage, collided, entries)
	if !ok {
		return false
	}
	m.next = target
	m.numbered = e.Sender == "rename" && collided
	if !sim && e.Sender != "copy" {
		r.paths.relocate(ctx.base, e.Path, target, m.numbered)
	}
	if m.numbered {
		e.Msg = ctx.conflict
	}
	if stage != "" && e.Sender == "copy" {
		ctx.entries.addFile(target)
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
	ext := suffix(m.next)
	counter, ok := strings.CutPrefix(path, strings.TrimSuffix(m.next, ext)+" ")
	if !ok {
		return false
	}
	counter, ok = strings.CutSuffix(counter, ext)
	n, err := strconv.Atoi(counter)
	return ok && err == nil && n >= 2 && strconv.Itoa(n) == counter
}
