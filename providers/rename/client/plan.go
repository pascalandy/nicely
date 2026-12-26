package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// key names one entry of one folder, whatever the spelling of its path.
type key struct {
	folder int
	name   string
}

func (c Change) key(path string) key { return key{c.folder, filepath.Base(path)} }

var numbered = regexp.MustCompile(`^\.~[1-9][0-9]*~$`)

// parse reads the listing of a dry run. Each line must match one input, in order.
func parse(listing []byte, inputs []Change, mode Mode) ([]Change, error) {
	arrow := " -> "
	if mode == Link {
		arrow = " => "
	}
	var changes []Change
	backup, next := "", 0
	for line := range strings.Lines(string(listing)) {
		line = strings.TrimSuffix(line, "\n")
		if rest, ok := strings.CutPrefix(line, "backup: "); ok && mode == Replace && backup == "" {
			backup = rest
			continue
		}
		found := -1
		for i := next; i < len(inputs); i++ {
			if strings.HasPrefix(line, toolPath(inputs[i].From)+arrow) {
				if found >= 0 {
					return nil, usage("arrow", "the arrow in a file name makes the plan ambiguous: "+inputs[i].From)
				}
				found = i
			}
		}
		if found < 0 && strings.HasPrefix(line, "mkdir: ") {
			// The next line gives the name with a slash, which checkTargets refuses.
			continue
		}
		if found < 0 {
			return nil, &RuntimeError{Detail: "unexpected line of perl-rename: " + line}
		}
		change := inputs[found]
		target := strings.TrimPrefix(line, toolPath(change.From)+arrow)
		change.To = callerPath(target, change.From)
		if backup != "" {
			name, ok := strings.CutPrefix(backup, target+" -> ")
			if !ok {
				return nil, &RuntimeError{Detail: "unexpected backup of perl-rename: " + backup}
			}
			change.Backup, backup = callerPath(name, change.From), ""
		}
		changes, next = append(changes, change), found+1
	}
	if backup != "" {
		return nil, &RuntimeError{Detail: "perl-rename planned a backup without a new name"}
	}
	return changes, nil
}

// checkTargets refuses each new name that the tool would accept in silence.
func (p *Plan) checkTargets(inputs []Change) error {
	sources, taken := map[key]bool{}, map[key]bool{}
	for _, c := range inputs {
		sources[c.key(c.From)] = true
	}
	for i := range p.Changes {
		c := &p.Changes[i]
		c.index = i
		prefix, _ := filepath.Split(c.From)
		name, inside := strings.CutPrefix(c.To, prefix)
		if !inside || !plain(name) || strings.Contains(name, "/") || name == "" || name == "." || name == ".." || len(name) > 255 {
			return &CodeError{Code: CodeInvalidName, Text: "invalid_name", Path: c.From, Detail: c.To}
		}
		k := key{c.folder, name}
		if sources[k] {
			return &CodeError{Code: CodeTargetExists, Text: "target_exists", Path: c.To}
		}
		if taken[k] {
			return &CodeError{Code: CodeNameCollision, Text: "name_collision", Path: c.To}
		}
		taken[k] = true
		old, err := os.Lstat(c.To)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fileError(c.To, err)
		}
		c.Occupied, c.old = true, old
		p.Occupied++
	}
	if p.request.Mode != Replace {
		return nil
	}
	for _, c := range p.Changes {
		if err := p.checkBackup(c, taken); err != nil {
			return err
		}
	}
	return nil
}

func (p *Plan) checkBackup(c Change, taken map[key]bool) error {
	if !c.Occupied {
		if c.Backup != "" {
			return conflict(c.To)
		}
		return nil
	}
	if !c.old.Mode().IsRegular() {
		return &CodeError{Code: CodeTargetExists, Text: "target_exists", Path: c.To}
	}
	if os.SameFile(c.source, c.old) {
		return usage("input", "both names are links to one file: "+c.To)
	}
	end, ok := strings.CutPrefix(c.Backup, c.To)
	if r := p.request; !ok || r.HasSuffix && end != r.Suffix || !r.HasSuffix && !numbered.MatchString(end) {
		// The tool takes a file such as a.~x~ for a numbered backup, and would replace it.
		return &CodeError{Code: CodeBackupExists, Text: "backup_exists", Path: c.Backup}
	}
	if len(filepath.Base(c.Backup)) > 255 {
		return &CodeError{Code: CodeInvalidName, Text: "invalid_name", Path: c.To, Detail: c.Backup}
	}
	k := c.key(c.Backup)
	if taken[k] {
		return &CodeError{Code: CodeNameCollision, Text: "name_collision", Path: c.Backup}
	}
	taken[k] = true
	if _, err := os.Lstat(c.Backup); err == nil {
		return &CodeError{Code: CodeBackupExists, Text: "backup_exists", Path: c.Backup}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fileError(c.Backup, err)
	}
	return nil
}

// Writable refuses a folder that takes no new name. A dry run finds it too.
func (p Plan) Writable() error {
	const write, search = 2, 1
	for _, c := range p.Changes {
		folder := p.folders[c.folder].prefix + "."
		if err := syscall.Access(folder, write|search); err != nil {
			return fileError(folder, err)
		}
	}
	return nil
}

// Consent refuses the occupied targets of a run. Only Replace accepts them, after consent.
func (p Plan) Consent() error {
	var paths []string
	for _, c := range p.Changes {
		if !c.Occupied {
			continue
		}
		if p.request.Mode != Replace {
			return &CodeError{Code: CodeTargetExists, Text: "target_exists", Path: c.To}
		}
		paths = append(paths, c.To)
	}
	if len(paths) != 0 && !p.request.Force {
		return &OverwriteError{Paths: paths}
	}
	return nil
}

// Accept records the consent of the user to replace the occupied targets.
func (p *Plan) Accept() { p.request.Force = true }
