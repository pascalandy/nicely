package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// The files of Taskwarrior 2 that import-v2 reads.
const pendingV2, completedV2 = "pending.data", "completed.data"

// parse reads a JSON array of tasks, or one JSON task per line.
func parse(raw []byte) ([]Task, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var list []Task
	for {
		var value any
		if err := d.Decode(&value); errors.Is(err, io.EOF) {
			return list, nil
		} else if err != nil {
			return nil, err
		}
		items, array := value.([]any)
		if !array {
			items = []any{value}
		}
		for _, item := range items {
			t, ok := item.(map[string]any)
			if !ok {
				return nil, errShape
			}
			list = append(list, t)
		}
	}
}

var errIdentity = errors.New("a UUID is no text, or stands twice")

// identify gives a task without a UUID one that depends on its content, so a repeat of the import never adds it twice.
func identify(list []Task) error {
	seen, given := map[string]int{}, map[string]bool{}
	for _, t := range list {
		if _, has := t["uuid"]; has {
			id := strings.ToLower(t.text("uuid"))
			// task keeps only the last of two tasks with one UUID, in silence.
			if id == "" || given[id] {
				return errIdentity
			}
			given[id] = true
			continue
		}
		raw, err := json.Marshal(t)
		if err != nil {
			return err
		}
		seen[string(raw)]++
		sum := sha256.Sum256(append(raw, byte(seen[string(raw)])))
		sum[6], sum[8] = sum[6]&0x0f|0x80, sum[8]&0x3f|0x80
		h := hex.EncodeToString(sum[:16])
		t["uuid"] = strings.Join([]string{h[:8], h[8:12], h[12:16], h[16:20], h[20:]}, "-")
	}
	return nil
}

// Import adds or updates the tasks of a JSON file. An update of an existing task needs an authorization.
func (c Client) Import(ctx context.Context, call provider.Call, w Write, input string) (Diff, error) {
	if err := checkFile(input); err != nil {
		return Diff{}, err
	}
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
	raw, err := os.ReadFile(input)
	if err != nil {
		return Diff{}, err
	}
	list, err := parse(raw)
	if err != nil || len(list) == 0 {
		return Diff{}, fail(CodeImportInvalid, "import_invalid", input)
	}
	for _, t := range list {
		// task adds a task without a description, which nobody can read.
		if strings.TrimSpace(t.text("description")) == "" {
			return Diff{}, fail(CodeImportInvalid, "import_invalid", input)
		}
	}
	if err := identify(list); errors.Is(err, errIdentity) {
		return Diff{}, fail(CodeImportInvalid, "import_invalid", input)
	} else if err != nil {
		return Diff{}, err
	}
	var d Diff
	err = private(func(dir string) error {
		data, err := json.Marshal(list)
		if err != nil {
			return err
		}
		staged := filepath.Join(dir, "tasks.json")
		if err := os.WriteFile(staged, data, 0o600); err != nil {
			return err
		}
		d, err = c.apply(ctx, call, w, func(p Place) error {
			if _, err := c.text(ctx, call, p, "import", staged); err != nil {
				return err
			}
			after, err := c.all(ctx, call, p)
			for _, t := range list {
				if _, there := after[strings.ToLower(t.text("uuid"))]; err == nil && !there {
					return errShape
				}
			}
			return err
		}, updates(w))
		return err
	})
	return d, err
}

// updates asks before an import replaces what a task holds.
func updates(w Write) func(Diff) error {
	return func(d Diff) error {
		if d.Changed > 0 && !w.Force {
			return &ConsentError{Reason: "import", Count: d.Changed}
		}
		return nil
	}
}

// ImportV2 adds the tasks that Taskwarrior 2 left in the data folder.
func (c Client) ImportV2(ctx context.Context, call provider.Call, w Write) (Diff, error) {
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
	files := []string{filepath.Join(p.Data, pendingV2), filepath.Join(p.Data, completedV2)}
	errs := []error{checkFile(files[0]), checkFile(files[1])}
	if !slices.Contains(errs, nil) {
		return Diff{}, errs[0]
	}
	return c.apply(ctx, call, w, func(p Place) error {
		_, err := c.text(ctx, call, p, "import-v2")
		return err
	}, updates(w))
}
