package client

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Mods are the attributes that a write sets. A nil value leaves an attribute as it is, and an empty one clears it.
type Mods struct {
	Values      map[string]string
	Tags, Drops []string
	Set         []string
	Text        string
}

var (
	tagName = regexp.MustCompile(`^[^\s+\-*/()<>^!%=~,:"'][^\s,:"'()]*$`)
	setting = regexp.MustCompile(`^([a-z][a-z0-9_.]*)=(.*)$`)
)

// order gives the attributes that have a flag of their own.
var order = []string{"project", "priority", "due", "scheduled", "wait", "until", "recur", "depends"}

// owned lists what --set leaves to a flag or a command.
var owned = append([]string{"description", "tags", "status", "uuid", "id", "annotations"}, order...)

// Words builds the arguments of a write. The text follows --, so task never reads it as an attribute or an override.
func (c Client) Words(ctx context.Context, call provider.Call, p Place, m Mods) ([]string, error) {
	var out []string
	for _, name := range order {
		value, given := m.Values[name]
		if !given {
			continue
		}
		if name == "project" {
			value = quoted(strings.TrimSpace(value))
		}
		out = append(out, name+":"+value)
	}
	for sign, tags := range map[string][]string{"+": m.Tags, "-": m.Drops} {
		for _, tag := range tags {
			if !tagName.MatchString(tag) {
				return nil, invalid("tag", "%s", tag)
			}
			out = append(out, sign+tag)
		}
	}
	slices.Sort(out)
	if len(m.Set) > 0 {
		// task adds an unknown attribute to the description in silence.
		known, err := c.columns(ctx, call, p)
		if err != nil {
			return nil, err
		}
		for _, s := range m.Set {
			parts := setting.FindStringSubmatch(s)
			if parts == nil || !slices.Contains(known, parts[1]) {
				return nil, invalid("set", "%s", s)
			}
			// These have a flag or a command of their own, with its own checks.
			if slices.Contains(owned, parts[1]) {
				return nil, invalid("set_owned", "%s", s)
			}
			out = append(out, parts[1]+":"+quoted(strings.TrimSpace(parts[2])))
		}
	}
	for _, w := range out {
		// task drops an attribute with a line break in silence.
		if strings.ContainsAny(w, "\n\r\x00") {
			return nil, invalid("one_line", "%q", w)
		}
		if strings.HasSuffix(w, `\`) {
			return nil, invalid("stored", "%s", w)
		}
		if leaks(w) {
			return nil, invalid("secret", "%s", w)
		}
	}
	if strings.ContainsRune(m.Text, 0) {
		return nil, invalid("text", "%q", m.Text)
	}
	if text := strings.TrimSpace(m.Text); text != "" {
		out = append(out, "--", quoted(text))
	}
	return out, nil
}
