package client

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/provider"
)

func checkName(field, name string) error {
	if strings.TrimSpace(name) != name || name == "" || strings.ContainsFunc(name, unicode.IsControl) || strings.HasPrefix(name, "+") {
		return &UsageError{Field: field, Detail: strconv.Quote(name)}
	}
	return nil
}

// words gives a project and its tags as Watson reads them.
func words(project string, tags []string) ([]string, error) {
	if err := checkName("project", project); err != nil {
		return nil, err
	}
	list := []string{"--", project}
	for _, tag := range tags {
		if err := checkName("tag", tag); err != nil {
			return nil, err
		}
		list = append(list, "+"+tag)
	}
	return list, nil
}

func holdsTags(have, want []string) bool {
	return !slices.ContainsFunc(want, func(tag string) bool { return !slices.Contains(have, tag) })
}

// Begin says how a timer starts.
type Begin struct {
	At      string
	NoGap   bool
	Stop    bool
	ID      string
	Project string
	Tags    []string
}

// timing gives the options for the start, and the second that the timer must then have. It is 0 for now.
func (b Begin) timing(before *snapshot) ([]string, int64, error) {
	if b.At != "" {
		at, err := moment("at", b.At)
		return []string{"--at", utc(at)}, at.Unix(), err
	}
	if !b.NoGap {
		return nil, 0, nil
	}
	if len(before.frames) == 0 {
		return nil, 0, &SubjectError{Code: CodeNoFrames, Subject: before.folder}
	}
	return []string{"--no-gap"}, before.frames[len(before.frames)-1].To, nil
}

// begun checks a start: at most the old timer became a frame, and the new one has the wanted values.
func (s *session) begun(result *Changed, project string, tags []string, at int64) error {
	after, err := s.after()
	if err != nil {
		return err
	}
	old := s.before
	count := len(old.frames)
	if len(after.frames) < count || !slices.EqualFunc(old.frames, after.frames[:count], same) {
		return errShape
	}
	if len(after.frames) > count {
		f := after.frames[count]
		if len(after.frames) != count+1 || old.timer == nil || f.Project != old.timer.Project || f.From != old.timer.From {
			return errShape
		}
		result.Frame = &f
	} else if old.timer != nil {
		return errShape
	}
	t := after.timer
	if t == nil || t.Project != project || !holdsTags(t.Tags, tags) || at != 0 && t.From != at {
		return errShape
	}
	return nil
}

// Start starts a timer.
func (c Client) Start(ctx context.Context, call provider.Call, w Write, b Begin) (Changed, error) {
	list, err := words(b.Project, b.Tags)
	if err != nil {
		return Changed{}, err
	}
	return c.apply(ctx, call, w, true, func(s *session, result *Changed) error {
		options, at, err := b.timing(s.before)
		if err != nil {
			return err
		}
		if _, err := s.run(ctx, utcZone, slices.Concat([]string{"start"}, options, list)...); err != nil {
			return explain(err, subject(s.before, b.Project))
		}
		return s.begun(result, b.Project, b.Tags, at)
	})
}

// subject names the running project, which most refusals of a timer are about.
func subject(before *snapshot, other string) string {
	if before.timer != nil {
		return before.timer.Project
	}
	return other
}

// Restart starts a timer with the project and the tags of a frame.
func (c Client) Restart(ctx context.Context, call provider.Call, w Write, b Begin) (Changed, error) {
	return c.apply(ctx, call, w, false, func(s *session, result *Changed) error {
		var from Frame
		var err error
		switch {
		case b.ID != "":
			if from, err = s.before.find(b.ID); err != nil {
				return err
			}
		case s.before.timer != nil:
			// Watson stops this timer first, so its frame is the last one.
			from = Frame{Project: s.before.timer.Project, Tags: s.before.timer.Tags}
		case len(s.before.frames) > 0:
			from = s.before.frames[len(s.before.frames)-1]
		default:
			return &SubjectError{Code: CodeNoFrames, Subject: s.before.folder}
		}
		options, at, err := b.timing(s.before)
		if err != nil {
			return err
		}
		args := append([]string{"restart"}, options...)
		if b.Stop {
			args = append(args, "--stop")
		}
		if from.ID != "" {
			args = append(args, "--", from.ID)
		}
		if _, err := s.run(ctx, utcZone, args...); err != nil {
			return explain(err, subject(s.before, from.Project))
		}
		return s.begun(result, from.Project, from.Tags, at)
	})
}

// Stop ends the timer and records its frame.
func (c Client) Stop(ctx context.Context, call provider.Call, w Write, at string) (Changed, error) {
	return c.apply(ctx, call, w, false, func(s *session, result *Changed) error {
		args, want := []string{"stop"}, int64(0)
		if at != "" {
			t, err := moment("at", at)
			if err != nil {
				return err
			}
			args, want = append(args, "--at", utc(t)), t.Unix()
		}
		if _, err := s.run(ctx, utcZone, args...); err != nil {
			return explain(err, subject(s.before, s.before.folder))
		}
		f, err := s.added()
		if err != nil {
			return err
		}
		old := s.before.timer
		if old == nil || f.Project != old.Project || f.From != old.From || !slices.Equal(f.Tags, old.Tags) || want != 0 && f.To != want {
			return errShape
		}
		after, err := s.after()
		if err != nil || after.timer != nil {
			return errShape
		}
		result.Frame = &f
		return nil
	})
}

// added gives the one frame that the run added behind the others.
func (s *session) added() (Frame, error) {
	after, err := s.after()
	if err != nil {
		return Frame{}, err
	}
	count := len(s.before.frames)
	if len(after.frames) != count+1 || !slices.EqualFunc(s.before.frames, after.frames[:count], same) {
		return Frame{}, errShape
	}
	return after.frames[count], nil
}

// Cancel drops the timer without a frame.
func (c Client) Cancel(ctx context.Context, call provider.Call, w Write) (Changed, error) {
	return c.apply(ctx, call, w, false, func(s *session, result *Changed) error {
		if s.before.timer != nil && !w.Force {
			return &ConsentError{Reason: "cancel", Subject: s.before.timer.Project}
		}
		if _, err := s.run(ctx, utcZone, "cancel"); err != nil {
			return explain(err, s.before.folder)
		}
		after, err := s.after()
		if err != nil || after.timer != nil || !slices.EqualFunc(s.before.frames, after.frames, same) {
			return errShape
		}
		result.Dropped = s.before.timer
		return nil
	})
}
