package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/pascalandy/nicely/sdk/provider"
)

// bulk is the number of tasks from which task itself asks for a confirmation.
const bulk = 3

// Diff is what a write changed, read back from the database.
type Diff struct {
	Added   int      `json:"added"`
	Changed int      `json:"changed"`
	Removed int      `json:"removed"`
	UUIDs   []string `json:"uuids"`
	Tasks   []Task   `json:"tasks"`
	// shifted counts the tasks whose working ID changed, and dropped those that became deleted.
	shifted, dropped int
}

func (d Diff) total() int { return d.Added + d.Changed + d.Removed }

// Write says how to run a change.
type Write struct {
	Place
	Dry, Force bool
}

// all gives every task by UUID. A folder without a database holds none.
func (c Client) all(ctx context.Context, call provider.Call, p Place) (map[string]Task, error) {
	if !hasDatabase(p) {
		return map[string]Task{}, nil
	}
	list, err := c.tasks(ctx, call, p, nil, false)
	if err != nil {
		return nil, err
	}
	found := map[string]Task{}
	for _, t := range list {
		found[t.text("uuid")] = t
	}
	return found, nil
}

// kept drops the keys that move without a change of the caller.
func kept(t Task) Task {
	t = maps.Clone(t)
	for _, key := range []string{"id", "urgency", "modified"} {
		delete(t, key)
	}
	return t
}

func compare(before, after map[string]Task) Diff {
	d := Diff{UUIDs: []string{}, Tasks: []Task{}}
	for _, id := range slices.Sorted(maps.Keys(after)) {
		old, known := before[id]
		if known && !reflect.DeepEqual(old["id"], after[id]["id"]) {
			d.shifted++
		}
		switch {
		case !known:
			d.Added++
		case !reflect.DeepEqual(kept(old), kept(after[id])):
			d.Changed++
			if after[id].text("status") == "deleted" && old.text("status") != "deleted" {
				d.dropped++
			}
		default:
			continue
		}
		d.UUIDs, d.Tasks = append(d.UUIDs, id), append(d.Tasks, after[id])
	}
	for _, id := range slices.Sorted(maps.Keys(before)) {
		if _, stays := after[id]; !stays {
			d.Removed++
			d.UUIDs = append(d.UUIDs, id)
		}
	}
	return d
}

// apply runs work on a private copy of the data folder and checks what it changed there.
// Only then, without a dry run, it runs work on the real folder and checks its own changes again.
// The caller holds the lock, from before its first read.
func (c Client) apply(ctx context.Context, call provider.Call, w Write, work func(Place) error, check func(Diff) error) (Diff, error) {
	before, err := c.all(ctx, call, w.Place)
	if err != nil {
		return Diff{}, err
	}
	var d Diff
	try := func(p Place, diff func(after map[string]Task) Diff) error {
		if err := work(p); err != nil {
			return err
		}
		after, err := c.all(ctx, call, p)
		if err != nil {
			return err
		}
		d = diff(after)
		return check(d)
	}
	err = private(func(dir string) error {
		if err := copyData(w.Data, dir); err != nil {
			return err
		}
		return try(Place{Data: dir, RC: w.RC}, func(after map[string]Task) Diff { return compare(before, after) })
	})
	if err != nil || w.Dry {
		return d, err
	}
	tried := d
	return d, try(w.Place, func(after map[string]Task) Diff { return mine(before, after, tried) })
}

// copyData copies the files of task, and never a hook or another file of the folder.
func copyData(from, to string) error {
	for _, name := range []string{database, database + "-wal", pendingV2, completedV2} {
		if err := copyFile(filepath.Join(from, name), filepath.Join(to, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if errors.Is(err, fs.ErrPermission) {
				return fail(CodePermissionDenied, "permission_denied", filepath.Join(from, name))
			}
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// Change is one command that task applies to the tasks of a filter.
type Change struct {
	Verb   string
	Filter []string
	Mods   []string
	// Scoped says that task limits this verb to the active context.
	Scoped bool
	// Asks says that the verb needs an authorization for a single task too.
	Asks bool
	// Loose says that a target may stay as it was, such as a modify to the same value.
	Loose bool
	// Recurrences applies the change to the other instances of a recurring task too.
	Recurrences bool
	// Want is what each target must hold afterwards.
	Want Mods
}

// Change resolves the filter first, then names each task by its UUID, so the write touches only what the filter found.
func (c Client) Change(ctx context.Context, call provider.Call, w Write, r Change) (Diff, error) {
	p, err := c.open(ctx, call, w.Place)
	if err != nil {
		return Diff{}, err
	}
	w.Place = p
	free, err := c.alone(ctx, call, w, p.Data)
	if err != nil {
		return Diff{}, err
	}
	defer free()
	targets, err := c.tasks(ctx, call, p, r.Filter, r.Scoped)
	if err != nil {
		return Diff{}, err
	}
	if len(targets) == 0 {
		return Diff{}, fail(CodeNoMatch, "no_match", expression(r.Filter))
	}
	if !w.Force && (r.Asks || len(targets) >= bulk) {
		return Diff{}, &ConsentError{Reason: "tasks", Detail: r.Verb, Count: len(targets)}
	}
	ids := uuids(targets)
	args := slices.Concat([]string{}, ids, []string{r.Verb}, r.Mods)
	if r.Recurrences {
		args = append([]string{"rc.recurrence.confirmation=yes"}, args...)
	}
	return c.apply(ctx, call, w, func(p Place) error {
		_, err := c.text(ctx, call, p, args...)
		if errors.Is(err, errEmpty) {
			return errShape
		}
		return err
	}, func(d Diff) error {
		if !w.Force && (d.dropped > 0 || d.Removed > 0 || d.total() >= bulk || r.Recurrences && d.total() > len(ids)) {
			return &ConsentError{Reason: "tasks", Detail: r.Verb, Count: d.total()}
		}
		for _, t := range d.Tasks {
			// Another instance of a recurring task keeps its own text until it changes too.
			if r.Verb != "duplicate" && !slices.Contains(ids, t.text("uuid")) {
				continue
			}
			if err := r.Want.altered(r.Verb, t); err != nil {
				return err
			}
		}
		// task purge exits 0 and changes nothing for a task that is not deleted.
		for _, id := range ids {
			if !r.Loose && r.Verb != "duplicate" && !slices.Contains(d.UUIDs, id) {
				return fail(CodeStateConflict, "state_conflict", id)
			}
		}
		if r.Verb == "duplicate" && d.Added < len(ids) {
			return errShape
		}
		return nil
	})
}

// Create adds one task with add or log.
func (c Client) Create(ctx context.Context, call provider.Call, w Write, verb string, mods []string, want Mods) (Diff, error) {
	p, err := c.locate(ctx, call, w.Place)
	if err != nil {
		return Diff{}, err
	}
	w.Place = p
	free, err := c.alone(ctx, call, w, p.Data)
	if err != nil {
		return Diff{}, err
	}
	defer free()
	return c.apply(ctx, call, w, func(p Place) error {
		_, err := c.text(ctx, call, p, append([]string{verb}, mods...)...)
		return err
	}, func(d Diff) error {
		if d.Added != 1 {
			return errShape
		}
		for _, t := range d.Tasks {
			if err := want.altered(verb, t); err != nil {
				return err
			}
		}
		return nil
	})
}

// Undo reverts the last change. task exits 0 also when nothing is left to undo.
func (c Client) Undo(ctx context.Context, call provider.Call, w Write) (Diff, error) {
	p, err := c.open(ctx, call, w.Place)
	if err != nil {
		return Diff{}, err
	}
	w.Place = p
	free, err := c.alone(ctx, call, w, p.Data)
	if err != nil {
		return Diff{}, err
	}
	defer free()
	if !w.Force {
		return Diff{}, &ConsentError{Reason: "undo"}
	}
	stats, err := c.Stats(ctx, call, p, nil)
	if err != nil {
		return Diff{}, err
	}
	if stats["undo_transactions"] == 0 {
		return Diff{}, fail(CodeNothingToUndo, "nothing_to_undo", p.Data)
	}
	return c.apply(ctx, call, w, func(p Place) error {
		_, err := c.text(ctx, call, p, "undo")
		return err
	}, func(Diff) error { return nil })
}

// Refresh makes the due instances of recurring tasks, deletes expired tasks, and numbers the working set again.
func (c Client) Refresh(ctx context.Context, call provider.Call, w Write) (Diff, int, error) {
	p, err := c.open(ctx, call, w.Place)
	if err != nil {
		return Diff{}, 0, err
	}
	w.Place = p
	free, err := c.alone(ctx, call, w, p.Data)
	if err != nil {
		return Diff{}, 0, err
	}
	defer free()
	d, err := c.apply(ctx, call, w, func(p Place) error {
		_, err := c.text(ctx, call, p, "rc.gc=1", "rc.recurrence=1", "_ids")
		return err
	}, func(d Diff) error {
		if !w.Force && (d.dropped > 0 || d.total() >= bulk) {
			return &ConsentError{Reason: "tasks", Detail: "refresh", Count: d.total()}
		}
		return nil
	})
	return d, d.shifted, err
}
