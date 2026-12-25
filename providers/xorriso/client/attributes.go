package client

import (
	"context"
	"crypto/rand"
	"os/user"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Attribute is one extended attribute.
type Attribute struct{ Name, Value string }

// Attributes holds what a listing does not show about an entry.
type Attributes struct {
	Entry    string
	Node     Node
	ACL      []string
	Extended []Attribute
	Flags    string
	Project  int64
	Filters  []string
}

// Attributes reads the ACL, the extended attributes, the chattr flags, the project, and the filters of an entry.
func (c Client) Attributes(ctx context.Context, call provider.Call, image, wanted string) (Attributes, error) {
	if err := c.ready(ctx, call); err != nil {
		return Attributes{}, err
	}
	im, err := c.readImage(ctx, call, image, image, 0)
	if err != nil {
		return Attributes{}, err
	}
	name, node, err := im.find(wanted)
	if err != nil {
		return Attributes{}, err
	}
	return c.attributes(ctx, call, image, name, node)
}

func (c Client) attributes(ctx context.Context, call provider.Call, image, name string, node Node) (Attributes, error) {
	mark := rand.Text()
	next := []string{"-print", mark}
	args := [][]string{allAttributes, input(image)}
	for _, command := range []string{"-getfacl", "-getfattr", "-lsattrd", "-get_projid"} {
		args = append(args, next, list(command, name))
	}
	args = append(args, next)
	if node.Type == typeFile {
		args = append(args, list("-show_stream", name))
	}
	text, err := c.exec(ctx, call, image, name, append(args, next)...)
	if err != nil {
		return Attributes{}, err
	}
	parts := strings.Split(text, mark+"\n")
	if len(parts) != 7 {
		return Attributes{}, broken("unknown report")
	}
	found := Attributes{Entry: name, Node: node}
	for _, line := range lines(parts[1]) {
		if line != "" && line[0] != '#' {
			found.ACL = append(found.ACL, line)
		}
	}
	for _, line := range lines(parts[2]) {
		if line == "" || line[0] == '#' {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		plain, clean := unescape(strings.TrimSuffix(strings.TrimPrefix(value, `"`), `"`))
		if !ok || !clean {
			return Attributes{}, broken("unknown attribute")
		}
		found.Extended = append(found.Extended, Attribute{key, plain})
	}
	flags, _, _ := strings.Cut(strings.TrimSpace(parts[3]), " ")
	found.Flags = strings.ReplaceAll(flags, "-", "")
	project, _, _ := strings.Cut(strings.TrimSpace(parts[4]), " ")
	if found.Project, err = strconv.ParseInt(project, 10, 64); err != nil {
		return Attributes{}, broken("unknown project")
	}
	if _, chain, ok := strings.Cut(parts[5], "' < "); ok {
		for step := range strings.SplitSeq(chain, " < ") {
			if step = strings.TrimSpace(step); strings.HasPrefix(step, "--") {
				found.Filters = append(found.Filters, step)
			}
		}
	}
	return found, nil
}

// Settings are the attributes that a caller changes. An empty text leaves an attribute as it is.
type Settings struct {
	Mode, Owner, Group, Modified, ACL, Flags, Project string
	Extended                                          []string
	Recursive                                         bool
}

var (
	octalMode  = regexp.MustCompile(`^0?[0-7]{3}$`)
	symbolMode = regexp.MustCompile(`^[ugoa]*[-+=][rwxXst]*(,[ugoa]*[-+=][rwxXst]*)*$`)
	decimal    = regexp.MustCompile(`^\d{1,10}$`)
	flagChange = regexp.MustCompile(`^[-+=][a-zA-Z]+$`)
	aclText    = regexp.MustCompile(`^(d(efault)?:)?[ugom][a-z]*:[^:,\s]*:[-rwx]+(,(d(efault)?:)?[ugom][a-z]*:[^:,\s]*:[-rwx]+)*$`)
)

// commands gives the arguments of xorriso, and one check for each setting.
func (s Settings) commands(name string) ([]string, []func(Attributes) bool, error) {
	var args []string
	var checks []func(Attributes) bool
	add := func(command string, check func(Attributes) bool, values ...string) {
		if s.Recursive {
			command += "_r"
		}
		args = append(args, list(command, append(values, name)...)...)
		checks = append(checks, check)
	}
	for _, id := range []string{s.Owner, s.Group, s.Project} {
		if id != "" && !decimal.MatchString(id) {
			return nil, nil, refuse(BadValue, id)
		}
	}
	if s.Mode != "" {
		if !octalMode.MatchString(s.Mode) && !symbolMode.MatchString(s.Mode) {
			return nil, nil, refuse(BadValue, s.Mode)
		}
		add("-chmod", func(a Attributes) bool {
			return s.ACL != "" || !octalMode.MatchString(s.Mode) || a.Node.Mode == modeText(s.Mode)
		}, s.modeArgument())
	}
	if s.Owner != "" {
		add("-chown", func(a Attributes) bool { return sameID(s.Owner, a.Node.Owner) }, s.Owner)
	}
	if s.Group != "" {
		add("-chgrp", func(a Attributes) bool { return sameID(s.Group, a.Node.Group) }, s.Group)
	}
	if s.ACL != "" {
		if !aclText.MatchString(s.ACL) {
			return nil, nil, refuse(BadValue, s.ACL)
		}
		add("-setfacl", func(a Attributes) bool { return hasACL(a.ACL, s.ACL) }, s.ACL)
	}
	for _, pair := range s.Extended {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || !strings.Contains(key, ".") || strings.HasPrefix(key, "-") || value == endOfList || strings.ContainsRune(pair, 0) {
			return nil, nil, refuse(BadValue, pair)
		}
		add("-setfattr", func(a Attributes) bool { return slices.Contains(a.Extended, Attribute{key, value}) }, key, value)
	}
	if s.Flags != "" {
		if !flagChange.MatchString(s.Flags) {
			return nil, nil, refuse(BadValue, s.Flags)
		}
		add("-chattr", func(a Attributes) bool {
			for _, flag := range s.Flags[1:] {
				if strings.ContainsRune(a.Flags, flag) == (s.Flags[0] == '-') {
					return false
				}
			}
			return s.Flags[0] != '=' || len(a.Flags) == len(s.Flags)-1
		}, s.Flags)
	}
	if s.Project != "" {
		id, err := strconv.ParseInt(s.Project, 10, 64)
		if err != nil || id > 1<<32-1 {
			return nil, nil, refuse(BadValue, s.Project)
		}
		add("-set_projid", func(a Attributes) bool { return a.Project == id }, number(id))
	}
	// The time comes last, because another change can set it.
	if s.Modified != "" {
		when, err := time.Parse(time.RFC3339, s.Modified)
		if err != nil || when.Unix() < 0 {
			return nil, nil, refuse(BadValue, s.Modified)
		}
		add("-alter_date", func(a Attributes) bool { return a.Node.Modified.Unix() == when.Unix() }, "m", "="+number(when.Unix()))
	}
	if len(checks) == 0 {
		return nil, nil, refuse(NothingToSet, name)
	}
	return args, checks, nil
}

// modeArgument starts a number with 0, because xorriso refuses it otherwise.
func (s Settings) modeArgument() string {
	if octalMode.MatchString(s.Mode) {
		return "0" + strings.TrimPrefix(s.Mode[:len(s.Mode)-3], "0") + s.Mode[len(s.Mode)-3:]
	}
	return s.Mode
}

func sameID(text string, id int64) bool {
	value, err := strconv.ParseInt(text, 10, 64)
	return err == nil && value == id
}

func modeText(octal string) string {
	value, _ := strconv.ParseUint(octal, 8, 32)
	text := []byte("rwxrwxrwx")
	for i := range text {
		if value&(1<<(8-i)) == 0 {
			text[i] = '-'
		}
	}
	return string(text)
}

var aclKinds = map[byte]string{'u': "user", 'g': "group", 'o': "other", 'm': "mask"}

// hasACL looks for each requested entry. xorriso prints full names, and the name of a known user.
func hasACL(got []string, wanted string) bool {
	for entry := range strings.SplitSeq(wanted, ",") {
		words := strings.Split(entry, ":")
		start := ""
		if len(words) == 4 {
			start, words = "default:", words[1:]
		}
		kind, id, rights := aclKinds[words[0][0]], words[1], []byte("---")
		for i, right := range "rwx" {
			if strings.ContainsRune(words[2], right) {
				rights[i] = byte(right)
			}
		}
		names := []string{id}
		if kind == "user" {
			if known, err := user.LookupId(id); err == nil {
				names = append(names, known.Username)
			}
		} else if known, err := user.LookupGroupId(id); err == nil {
			names = append(names, known.Name)
		}
		if !slices.ContainsFunc(names, func(name string) bool {
			return slices.Contains(got, start+kind+":"+name+":"+string(rights)) || name == "" && slices.Contains(got, start+kind+"::"+string(rights))
		}) {
			return false
		}
	}
	return true
}

// Set changes attributes of an entry, and reads each one back.
func (c Client) Set(ctx context.Context, call provider.Call, image, wanted string, settings Settings, target Target) (Written, error) {
	return c.rewrite(ctx, call, image, target, func(old *Image) (edit, error) {
		name, _, err := old.find(wanted)
		if err != nil {
			return edit{}, err
		}
		args, checks, err := settings.commands(name)
		if err != nil {
			return edit{}, err
		}
		return edit{
			args:    args,
			touched: func(entry string) bool { return entry == name || settings.Recursive && inside(name)(entry) },
			check: func(stage string, now *Image) (int, error) {
				got, err := c.attributes(ctx, call, stage, name, now.Nodes[name])
				if err != nil {
					return 0, err
				}
				for _, check := range checks {
					if !check(got) {
						return 0, broken("a setting differs from the request")
					}
				}
				return len(checks), nil
			},
		}, nil
	})
}
