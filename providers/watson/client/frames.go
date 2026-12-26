package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Add records a frame that no timer measured.
func (c Client) Add(ctx context.Context, call provider.Call, w Write, project string, tags []string, from, to string) (Changed, error) {
	list, err := words(project, tags)
	if err != nil {
		return Changed{}, err
	}
	first, err := moment("time", from)
	if err != nil {
		return Changed{}, err
	}
	last, err := moment("time", to)
	if err != nil {
		return Changed{}, err
	}
	return c.apply(ctx, call, w, true, func(s *session, result *Changed) error {
		if _, err := s.run(ctx, utcZone, slices.Concat([]string{"add", "--from", utc(first), "--to", utc(last)}, list)...); err != nil {
			reason := from + " to " + to
			if first.Compare(last) <= 0 {
				reason = project
			}
			return explain(err, reason)
		}
		f, err := s.added()
		if err != nil {
			return err
		}
		if f.Project != project || f.From != first.Unix() || f.To != last.Unix() || !holdsTags(f.Tags, tags) {
			return errShape
		}
		for _, old := range s.before.frames {
			if old.ID = f.ID; same(old, f) && !w.Force {
				return &ConsentError{Reason: "duplicate", Subject: project}
			}
		}
		result.Frame = &f
		return nil
	})
}

// Rename gives a project or a tag another name in every frame.
func (c Client) Rename(ctx context.Context, call provider.Call, w Write, kind, old, name string) (Changed, error) {
	if err := checkName(kind, name); err != nil {
		return Changed{}, err
	}
	if old == name {
		return Changed{}, &UsageError{Field: "same", Detail: name}
	}
	return c.apply(ctx, call, w, false, func(s *session, result *Changed) error {
		names := s.before.names(kind)
		if !slices.Contains(names, old) {
			return &SubjectError{Code: CodeUnknownName, Subject: old}
		}
		if slices.Contains(names, name) && !w.Force {
			return &ConsentError{Reason: "join", Subject: name}
		}
		if _, err := s.run(ctx, utcZone, "rename", "--", kind, old, name); err != nil {
			return explain(err, old)
		}
		after, err := s.after()
		if err != nil {
			return err
		}
		want := slices.Clone(s.before.frames)
		for i, f := range want {
			switch {
			case kind == "project" && f.Project == old:
				want[i].Project = name
				result.Touched++
			case kind == "tag" && slices.Contains(f.Tags, old):
				want[i].Tags = slices.Clone(f.Tags)
				for at, tag := range f.Tags {
					if tag == old {
						want[i].Tags[at] = name
					}
				}
				result.Touched++
			}
		}
		if !slices.EqualFunc(want, after.frames, same) {
			return errShape
		}
		return nil
	})
}

// Remove deletes one frame.
func (c Client) Remove(ctx context.Context, call provider.Call, w Write, id string) (Changed, error) {
	return c.apply(ctx, call, w, false, func(s *session, result *Changed) error {
		f, err := s.before.find(id)
		if err != nil {
			return err
		}
		if !w.Force {
			return &ConsentError{Reason: "remove", Subject: f.ID}
		}
		if _, err := s.run(ctx, utcZone, "remove", "--force", "--", f.ID); err != nil {
			return explain(err, f.ID)
		}
		after, err := s.after()
		if err != nil {
			return err
		}
		want := slices.Clone(s.before.frames)
		at := slices.IndexFunc(want, func(o Frame) bool { return o.ID == f.ID })
		if !slices.EqualFunc(slices.Delete(want, at, at+1), after.frames, same) {
			return errShape
		}
		result.Frame = &f
		return nil
	})
}

var mergeCounts = regexp.MustCompile(`^(\d+) +frames will be left unchanged\n(\d+) +frames will be merged\n(\d+) +frames will need to be resolved\n`)

// Merge adds the frames of another frames file.
func (c Client) Merge(ctx context.Context, call provider.Call, w Write, input string) (Changed, error) {
	return c.apply(ctx, call, w, true, func(s *session, result *Changed) error {
		raw, err := readFile(input, "input")
		if err != nil {
			return err
		}
		if err := platform.CheckDistinctPaths(input, s.before.folder+"/"+framesFile); errors.Is(err, platform.ErrSamePath) {
			return &UsageError{Field: "input", Detail: err.Error()}
		}
		other, good := parseFrames(raw)
		seen := map[string]bool{}
		for _, f := range other {
			good, seen[f.ID] = good && !seen[f.ID], true
		}
		if !good {
			return &SubjectError{Code: CodeInvalidInput, Subject: input}
		}
		file := filepath.Join(s.dir, "input")
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			return &RuntimeError{Err: err}
		}
		// Without --force, Watson prints the counts and then asks a question, which an empty stdin ends.
		out, err := s.run(ctx, utcZone, "merge", "--", file)
		var asked *exitError
		if errors.As(err, &asked) && strings.TrimSpace(asked.stderr) == "Aborted!" {
			out, err = asked.stdout, nil
		}
		if err != nil {
			return explain(err, input)
		}
		counts := mergeCounts.FindStringSubmatch(out)
		if counts == nil {
			return errShape
		}
		if counts[3] != "0" {
			return &SubjectError{Code: CodeMergeConflict, Subject: input}
		}
		if counts[2] != "0" {
			if _, err := s.run(ctx, utcZone, "merge", "--force", "--", file); err != nil {
				return explain(err, input)
			}
		}
		after, err := s.after()
		if err != nil {
			return err
		}
		want := slices.Clone(s.before.frames)
		for _, f := range other {
			if !slices.ContainsFunc(s.before.frames, func(o Frame) bool { return o.ID == f.ID }) {
				want = append(want, f)
				result.Touched++
			}
		}
		if strconv.Itoa(result.Touched) != counts[2] || !slices.EqualFunc(want, after.frames, same) {
			return errShape
		}
		return nil
	})
}
