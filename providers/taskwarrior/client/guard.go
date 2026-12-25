package client

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/config"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// lockWait is how long a write waits for another write of Nicely on the same list.
const lockWait = 30 * time.Second

// hold lets one write of Nicely at a time work on a data folder or a config file.
// The lock lives in the state folder of Nicely, because the data folder belongs to task.
func (c Client) hold(ctx context.Context, call provider.Call, p Place, path string) (func(), error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(full); err == nil {
		full = real
	}
	home, _ := os.UserHomeDir()
	state := config.Locate(home, os.LookupEnv).State
	if state == "" {
		return nil, errShape
	}
	sum := sha256.Sum256([]byte(full))
	free, err := platform.Lock(ctx, filepath.Join(state, program+"warrior", hex.EncodeToString(sum[:8])+".lock"), lockWait)
	if errors.Is(err, platform.ErrLocked) {
		return nil, fail(CodeDataLocked, "data_locked", path)
	}
	if err != nil && ctx.Err() != nil {
		// sdk/wrap knows which signal ended the call.
		if _, stopped := c.text(ctx, call, p, "_columns"); stopped != nil {
			return nil, stopped
		}
	}
	return free, err
}

// alone holds the lock of a real write. The caller takes it before its first read, so that no other write of Nicely
// comes between a check and its change. A dry run leaves no lock file.
func (c Client) alone(ctx context.Context, call provider.Call, w Write, path string) (func(), error) {
	if w.Dry {
		return func() {}, nil
	}
	return c.hold(ctx, call, w.Place, path)
}

// title recognizes a new task after a rehearsal, because task gives it another UUID each time.
func title(t Task) string {
	return fmt.Sprintf("%s\x00%s\x00%v", t.text("description"), t.text("parent"), t["imask"])
}

// mine compares the real folder, and leaves out what another program changed there since the rehearsal.
func mine(before, after map[string]Task, tried Diff) Diff {
	all := compare(before, after)
	before, after = maps.Clone(before), maps.Clone(after)
	fresh := map[string]int{}
	for _, t := range tried.Tasks {
		if _, known := before[t.text("uuid")]; !known {
			fresh[title(t)]++
		}
	}
	for id := range before {
		if !slices.Contains(tried.UUIDs, id) {
			delete(before, id)
			delete(after, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(after)) {
		if _, known := before[id]; known {
			continue
		}
		if name := title(after[id]); fresh[name] > 0 {
			fresh[name]--
		} else {
			delete(after, id)
		}
	}
	d := compare(before, after)
	d.shifted = all.shifted
	return d
}

// leaks finds a reference to a secret of the config file. task replaces it with its value, also inside an attribute.
func leaks(text string) bool { return secretReference.MatchString(text) }

var secretReference = regexp.MustCompile(`(?i)\brc[.:][a-z0-9_.]*(?:` + secretWords + `)`)

// quoted keeps the quotes around a whole text, which task removes. A backslash has no safe form, so stored checks the result.
func quoted(text string) string {
	if len(text) < 2 || text[0] != text[len(text)-1] || strings.Contains(text, `\`) {
		return text
	}
	switch text[0] {
	case '"':
		return "'" + text + "'"
	case '\'':
		return `"` + text + `"`
	}
	return text
}

// altered refuses a text, a project, or a set value that task stored in another form.
func (m Mods) altered(verb string, t Task) error {
	// A broken attribute can spill into the text, so the attributes come first.
	if project := strings.TrimSpace(m.Values["project"]); project != "" && t.text("project") != project {
		return invalid("stored", "%s", project)
	}
	for _, s := range m.Set {
		// A date or a number has another form in the answer, but holds no quote and no backslash.
		name, value, _ := strings.Cut(s, "=")
		if value = strings.TrimSpace(value); strings.ContainsAny(value, `"'\`) && t.text(name) != value {
			return invalid("stored", "%s", value)
		}
	}
	text, has := strings.TrimSpace(m.Text), t.text("description")
	good := true
	switch verb {
	case "append":
		good = strings.HasSuffix(has, text)
	case "prepend":
		good = strings.HasPrefix(has, text)
	case "annotate":
		notes, _ := t["annotations"].([]any)
		good = slices.ContainsFunc(notes, func(n any) bool { note, _ := n.(map[string]any); return note["description"] == text })
	case "denotate":
	default:
		good = text == "" || has == text
	}
	if !good {
		return invalid("stored", "%s", text)
	}
	return nil
}
