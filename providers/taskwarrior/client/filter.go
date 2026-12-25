package client

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Task is one task as export gives it. A UDA can add any key, so the keys stay open.
type Task map[string]any

func (t Task) text(key string) string { s, _ := t[key].(string); return s }

var (
	override  = regexp.MustCompile(`^(?:rc[.:]|--)`)
	attribute = regexp.MustCompile(`^([a-z_][a-z0-9_]*)((?:\.[a-z]+)*):(.*)$`)
)

// checkWords refuses a word that changes the config of task, and an unknown attribute, which would match nothing in silence.
func (c Client) checkWords(ctx context.Context, call provider.Call, p Place, words []string) error {
	var names []string
	for _, w := range words {
		if override.MatchString(w) {
			return invalid("filter", "%s", w)
		}
		if leaks(w) {
			return invalid("secret", "%s", w)
		}
		if strings.TrimSpace(w) == "" || strings.ContainsAny(w, "\n\x00") {
			return invalid("filter", "%q", w)
		}
		if m := attribute.FindStringSubmatch(w); m != nil {
			names = append(names, m[1])
		}
	}
	if len(names) == 0 {
		return nil
	}
	known, err := c.columns(ctx, call, p)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !slices.ContainsFunc(append(known, "limit"), func(k string) bool { return strings.HasPrefix(k, name) }) {
			return invalid("attribute", "%s", name)
		}
	}
	return nil
}

func (c Client) columns(ctx context.Context, call provider.Call, p Place) ([]string, error) {
	out, err := c.text(ctx, call, p, "_columns")
	return strings.Fields(out), err
}

// expression joins the words of a filter for a config value. task splits that value again, so a value with a space needs quotes.
// The filter never stands on the command line, where task would run a word such as delete as a command.
func expression(words []string) string {
	joined, plain := make([]string, len(words)), !slices.ContainsFunc(words, operator.MatchString)
	for i, w := range words {
		joined[i] = w
		if plain && bareWord.MatchString(w) && !slices.Contains([]string{"and", "or", "xor"}, w) && !identity.MatchString(w) {
			// task refuses a word that is or shortens a command, such as report. Its manual gives this as the same search.
			joined[i] = "description.contains:" + w
		}
		if m := attribute.FindStringSubmatch(w); m != nil && strings.Contains(m[3], " ") && !strings.HasPrefix(m[3], `"`) {
			joined[i] = m[1] + m[2] + `:"` + strings.ReplaceAll(m[3], `"`, `\"`) + `"`
		}
	}
	return strings.Join(joined, " ")
}

// tasks exports the tasks of a filter. With scoped, the active context applies too.
func (c Client) tasks(ctx context.Context, call provider.Call, p Place, words []string, scoped bool) ([]Task, error) {
	if err := c.checkWords(ctx, call, p, words); err != nil {
		return nil, err
	}
	filter := expression(words)
	if filter != "" {
		filter = "( " + filter + " )"
	}
	if scoped && !direct(words) {
		active, err := c.active(ctx, call, p)
		if err != nil {
			return nil, err
		}
		filter = strings.TrimSpace(active + " " + filter)
	}
	return c.export(ctx, call, p, "rc.report.ncly.columns=uuid", "rc.report.ncly.context=0", "rc.report.ncly.filter="+filter, "export", "ncly")
}

var (
	bareWord = regexp.MustCompile(`^\pL[\pL\pN_-]*$`)
	operator = regexp.MustCompile(`^(?:[<>=!~+*/-]+|_\w+_)$`)
)

var identity = regexp.MustCompile(`^(?:\d[\d,-]*|[0-9a-f]{8}(?:-[0-9a-f-]*)?)$`)

// direct says that a filter names a task by its ID or UUID. task then leaves the active context out.
func direct(words []string) bool { return slices.ContainsFunc(words, identity.MatchString) }

// active gives the filter of the active context. task export ignores the context, so a scoped filter adds it.
func (c Client) active(ctx context.Context, call provider.Call, p Place) (string, error) {
	name, err := c.value(ctx, call, p, "rc.context")
	if err != nil || name == "" {
		return "", err
	}
	for _, key := range []string{"rc.context." + name + ".read", "rc.context." + name} {
		filter, err := c.value(ctx, call, p, key)
		if err != nil {
			return "", err
		}
		if filter != "" {
			return "( " + filter + " )", nil
		}
	}
	return "", nil
}

func (c Client) export(ctx context.Context, call provider.Call, p Place, args ...string) ([]Task, error) {
	out, err := c.raw(ctx, call, p, append([]string{"rc.exit.on.missing.db=1"}, args...)...)
	if err != nil {
		return nil, err
	}
	return decode(out)
}

// decode refuses an answer that is cut, or that holds a task without its identity.
func decode(out string) ([]Task, error) {
	d := json.NewDecoder(strings.NewReader(out))
	d.UseNumber()
	list := []Task{}
	if err := d.Decode(&list); err != nil || list == nil || d.More() {
		return nil, errShape
	}
	for _, t := range list {
		if t.text("uuid") == "" || t.text("status") == "" {
			return nil, errShape
		}
	}
	return list, nil
}

func uuids(list []Task) []string {
	out := make([]string, len(list))
	for i, t := range list {
		out[i] = t.text("uuid")
	}
	return out
}
