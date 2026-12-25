package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// secret names a setting whose value never leaves task, and never enters through a flag.
var secret = regexp.MustCompile(`(?i)` + secretWords)

const secretWords = `secret|credential|password|token|access_key`

// hidden stands for the value of a secret.
const hidden = "[hidden]"

// Setting is one setting of task.
type Setting struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Settings gives each setting whose name contains part.
func (c Client) Settings(ctx context.Context, call provider.Call, p Place, part string) ([]Setting, error) {
	all, err := c.settings(ctx, call, p)
	found := []Setting{}
	for _, s := range all {
		if !strings.Contains(s.Name, part) {
			continue
		}
		if secret.MatchString(s.Name) && s.Value != "" {
			s.Value = hidden
		}
		found = append(found, s)
	}
	return found, err
}

// settings gives what task reads, without the overrides of this package.
func (c Client) settings(ctx context.Context, call provider.Call, p Place) ([]Setting, error) {
	out, err := c.text(ctx, call, p, "_show")
	if err != nil {
		return nil, err
	}
	var own []string
	for _, f := range fixed {
		name, _, _ := strings.Cut(strings.TrimPrefix(f, "rc."), "=")
		own = append(own, name)
	}
	all := []Setting{}
	for _, line := range lines(out) {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errShape
		}
		if !slices.Contains(own, name) {
			all = append(all, Setting{name, value})
		}
	}
	if len(all) == 0 {
		return nil, errShape
	}
	return all, nil
}

func lookup(all []Setting, name string) string {
	for _, s := range all {
		if s.Name == name {
			return s.Value
		}
	}
	return ""
}

// Edit is one change of the config file.
type Edit struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Previous string `json:"previous"`
	Changed  bool   `json:"changed"`
}

// configFile finds the file that task reads, in the order of its manual.
func configFile(p Place) (string, error) {
	home, _ := os.UserHomeDir()
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	named := p.RC
	if named == "" {
		named = expand(os.Getenv("TASKRC"))
	}
	if named != "" {
		return named, checkFile(named)
	}
	for _, file := range []string{filepath.Join(home, ".taskrc"), filepath.Join(base, "task", "taskrc")} {
		if err := checkFile(file); err == nil {
			return file, nil
		}
	}
	return "", fail(CodeConfigNotFound, "config_not_found", filepath.Join(home, ".taskrc"))
}

// entry finds a setting in the text of a config file. The last line of a name wins, as in task.
func entry(file, name string) (string, bool, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", false, err
	}
	found, present := "", false
	for line := range strings.Lines(string(raw)) {
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == name {
			value, _, _ = strings.Cut(value, "#")
			found, present = strings.TrimSpace(value), true
		}
	}
	return found, present, nil
}

var settingName = regexp.MustCompile(`^[a-z_][A-Za-z0-9_.-]*$`)

// Configure sets a setting, or removes it when value is nil. It asks before it replaces or removes an entry of the file.
func (c Client) Configure(ctx context.Context, call provider.Call, w Write, name string, value *string) (Edit, error) {
	if !settingName.MatchString(name) {
		return Edit{}, invalid("setting", "%s", name)
	}
	if secret.MatchString(name) {
		return Edit{}, invalid("secret", "%s", name)
	}
	if value != nil && strings.ContainsAny(*value, "\n#\x00") {
		return Edit{}, invalid("setting_value", "%q", *value)
	}
	file, err := configFile(w.Place)
	if err != nil {
		return Edit{}, err
	}
	// The probe of task comes before any answer.
	if _, err := c.columns(ctx, call, w.Place); err != nil {
		return Edit{}, err
	}
	old, present, err := entry(file, name)
	if err != nil {
		return Edit{}, err
	}
	e := Edit{File: file, Name: name, Previous: old, Changed: true}
	if value == nil && !present {
		return Edit{}, fail(CodeNoMatch, "no_setting", name)
	}
	if value != nil {
		e.Value = *value
		e.Changed = !present || old != *value
	}
	if !e.Changed {
		return e, nil
	}
	if present && !w.Force {
		return Edit{}, &ConsentError{Reason: "setting", Detail: name}
	}
	if w.Dry {
		return e, writable(file)
	}
	free, err := c.hold(ctx, call, w.Place, file)
	if err != nil {
		return Edit{}, err
	}
	defer free()
	args := []string{"config", name}
	if value != nil {
		args = append(args, *value)
	}
	if _, err := c.text(ctx, call, w.Place, args...); err != nil {
		return Edit{}, err
	}
	now, stays, err := entry(file, name)
	if err == nil && (stays != (value != nil) || stays && now != strings.TrimSpace(*value)) {
		err = errShape
	}
	return e, err
}

func writable(file string) error {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND, 0)
	if errors.Is(err, os.ErrPermission) {
		return fail(CodePermissionDenied, "permission_denied", file)
	}
	if err != nil {
		return err
	}
	return f.Close()
}

// Context is a named filter.
type Context struct {
	Name   string `json:"name"`
	Read   string `json:"read"`
	Write  string `json:"write"`
	Active bool   `json:"active"`
}

// Contexts lists the contexts of the config.
func (c Client) Contexts(ctx context.Context, call provider.Call, p Place) ([]Context, error) {
	names, err := c.text(ctx, call, p, "_context")
	if err != nil {
		return nil, err
	}
	all, err := c.settings(ctx, call, p)
	if err != nil {
		return nil, err
	}
	list := []Context{}
	for _, name := range lines(names) {
		read := lookup(all, "context."+name+".read")
		if read == "" {
			read = lookup(all, "context."+name)
		}
		list = append(list, Context{Name: name, Read: read, Write: lookup(all, "context."+name+".write"), Active: lookup(all, "context") == name})
	}
	return list, nil
}

var contextName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// EditContext defines, activates, leaves, or deletes a context. Verb is define, set, none, or delete.
func (c Client) EditContext(ctx context.Context, call provider.Call, w Write, verb, name string, words []string) (Context, bool, error) {
	file, err := configFile(w.Place)
	if err != nil {
		return Context{}, false, err
	}
	list, err := c.Contexts(ctx, call, w.Place)
	if err != nil {
		return Context{}, false, err
	}
	reserved := []string{"list", "show", "none", "define", "delete"}
	if verb != "none" && (!contextName.MatchString(name) || slices.Contains(reserved, name)) {
		return Context{}, false, invalid("context", "%s", name)
	}
	at := slices.IndexFunc(list, func(x Context) bool { return x.Name == name || verb == "none" && x.Active })
	args := []string{"context", name}
	switch verb {
	case "none":
		if at < 0 {
			return Context{}, false, nil
		}
		args = []string{"context", "none"}
	case "define":
		// task accepts a broken filter here, and then fails on each later command.
		p, err := c.open(ctx, call, w.Place)
		if err != nil {
			return Context{}, false, err
		}
		if _, err := c.tasks(ctx, call, p, words, false); err != nil {
			return Context{}, false, err
		}
		if at >= 0 && !w.Force {
			return Context{}, false, &ConsentError{Reason: "context", Detail: name}
		}
		args = []string{"context", "define", name, expression(words)}
	case "delete":
		args = []string{"context", "delete", name}
	}
	if verb != "define" && at < 0 {
		return Context{}, false, fail(CodeNoMatch, "no_context", name)
	}
	if verb == "delete" && !w.Force {
		return Context{}, false, &ConsentError{Reason: "context", Detail: name}
	}
	if w.Dry {
		plan := Context{Name: name, Read: expression(words), Active: verb == "set"}
		if at >= 0 && verb != "define" {
			plan = list[at]
			plan.Active = verb == "set"
		}
		return plan, true, writable(file)
	}
	free, err := c.hold(ctx, call, w.Place, file)
	if err != nil {
		return Context{}, false, err
	}
	defer free()
	if _, err := c.text(ctx, call, w.Place, args...); err != nil {
		return Context{}, false, err
	}
	now, err := c.Contexts(ctx, call, w.Place)
	if err != nil {
		return Context{}, false, err
	}
	if verb == "none" {
		name = list[at].Name
	}
	i := slices.IndexFunc(now, func(x Context) bool { return x.Name == name })
	switch {
	case verb == "delete" && i < 0:
		return list[at], true, nil
	case i < 0 || verb == "set" && !now[i].Active || verb == "none" && now[i].Active || verb == "define" && now[i].Read == "":
		return Context{}, false, errShape
	}
	return now[i], true, nil
}
