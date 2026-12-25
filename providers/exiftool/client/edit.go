package client

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Change is what one write asks for. Each field holds words that the caller gave.
type Change struct {
	// Assign, Add, and Remove hold TAG=VALUE, and FromFile holds TAG=PATH.
	Assign, Add, Remove, FromFile []string
}

func (ch Change) empty() bool {
	return len(ch.Assign)+len(ch.Add)+len(ch.Remove)+len(ch.FromFile) == 0
}

func fixed(args ...string) func(scratch) ([]string, error) {
	return func(scratch) ([]string, error) { return args, nil }
}

func (ch Change) args() (func(scratch) ([]string, error), []string, error) {
	var args, files, tags []string
	for _, group := range []struct {
		pairs    []string
		operator string
	}{{ch.Assign, "="}, {ch.Add, "+="}, {ch.Remove, "-="}} {
		for _, pair := range group.pairs {
			tag, value, err := split(pair)
			if err != nil {
				return nil, nil, err
			}
			args = append(args, "-"+tag+group.operator+value)
		}
	}
	for _, pair := range ch.FromFile {
		tag, path, err := split(pair)
		if err != nil {
			return nil, nil, err
		}
		if err := checkInput(path); err != nil {
			return nil, nil, err
		}
		tags, files = append(tags, tag), append(files, path)
	}
	return func(s scratch) ([]string, error) {
		all := append([]string{}, args...)
		for i, path := range files {
			link, err := s.link("value-"+string(rune('a'+i%26))+strings.Repeat("x", i/26), path)
			if err != nil {
				return nil, err
			}
			all = append(all, "-"+tags[i]+"<="+link)
		}
		return all, nil
	}, files, nil
}

// Set writes, adds, or removes values of tags.
func (c Client) Set(ctx context.Context, call provider.Call, input string, ch Change, t Target) (Written, error) {
	if ch.empty() {
		return Written{}, usage("no_assignment", input)
	}
	args, files, err := ch.args()
	if err != nil {
		return Written{}, err
	}
	return c.write(ctx, call, job{input: input, also: files, args: args, strict: true}, t)
}

// Strip removes all metadata, or only some groups, and keeps the tags of keep.
// Unless everything is set, it also keeps what a reader needs to show the image.
func (c Client) Strip(ctx context.Context, call provider.Call, input string, groups, keep []string, everything bool, t Target) (Written, error) {
	args, position := []string{"-all="}, len(groups) == 0
	if len(groups) > 0 {
		args = nil
	}
	for _, group := range groups {
		if !groupForm.MatchString(group) || strings.EqualFold(group, "progress") {
			return Written{}, usage("group", group)
		}
		args = append(args, "-"+group+":all=")
		if strings.EqualFold(group, "GPS") {
			// The group GPS is only a part of Exif. XMP and videos hold positions too.
			for _, tag := range positionTags {
				args = append(args, "-"+tag+"=")
			}
			position = true
		}
	}
	var kept []string
	if !everything && len(groups) == 0 {
		kept = []string{"-ColorSpaceTags", "-Orientation"}
	}
	for _, tag := range keep {
		if name := strings.ToLower(tag); strings.ContainsAny(name, "*?") || strings.Contains(name, "gps") || strings.Contains(name, "location") || strings.HasSuffix(name, "all") {
			position = false
		}
		if err := checkSourceTag(tag); err != nil {
			return Written{}, err
		}
		arg, err := readArg(tag)
		if err != nil {
			return Written{}, err
		}
		kept = append(kept, arg)
	}
	if len(kept) > 0 {
		args = append(append(args, "-tagsFromFile", "@"), kept...)
	}
	return c.write(ctx, call, job{input: input, args: fixed(args...), strict: true, unchanged: true, refusePDF: true, noPosition: position}, t)
}

// Copy takes tags from another file. Without tags, it takes every writable one.
func (c Client) Copy(ctx context.Context, call provider.Call, source, input string, tags []string, t Target) (Written, error) {
	selected := []string{"-all:all"}
	if len(tags) > 0 {
		selected = nil
	}
	for _, tag := range tags {
		if err := checkSourceTag(tag); err != nil {
			return Written{}, err
		}
		arg, err := readArg(tag)
		if err != nil {
			return Written{}, err
		}
		selected = append(selected, arg)
	}
	if err := checkInput(source); err != nil {
		return Written{}, err
	}
	if _, err := c.whole(ctx, call, source); err != nil {
		return Written{}, err
	}
	return c.write(ctx, call, job{input: input, also: []string{source}, args: func(s scratch) ([]string, error) {
		link, err := s.link("source"+extension(source), source)
		return append([]string{"-tagsFromFile", link}, selected...), err
	}}, t)
}

// Shift moves dates by an amount such as "-0:0:0 1:30:0". Without tags, it moves
// the three dates of a photo.
func (c Client) Shift(ctx context.Context, call provider.Call, input, by string, tags []string, t Target) (Written, error) {
	if !shiftForm.MatchString(by) {
		return Written{}, usage("shift", by)
	}
	operator := "+="
	if strings.HasPrefix(by, "-") {
		operator = "-="
	}
	by = strings.TrimLeft(by, "+-")
	if len(tags) == 0 {
		tags = []string{"AllDates"}
	}
	var args []string
	for _, tag := range tags {
		if err := checkWriteTag(tag); err != nil {
			return Written{}, err
		}
		args = append(args, "-"+tag+operator+by)
	}
	return c.write(ctx, call, job{input: input, args: fixed(args...), strict: true}, t)
}

// Geotag writes the position that a GPS track gives for the date of a photo.
func (c Client) Geotag(ctx context.Context, call provider.Call, input, track, offset, sync string, t Target) (Written, error) {
	var tail []string
	if sync != "" {
		if !syncForm.MatchString(sync) {
			return Written{}, usage("sync", sync)
		}
		tail = append(tail, "-Geosync="+sync)
	}
	if offset != "" {
		if !offsetForm.MatchString(offset) {
			return Written{}, usage("offset", offset)
		}
		tail = append(tail, "-Geotime<${DateTimeOriginal#}"+offset)
	}
	return c.write(ctx, call, job{input: input, also: []string{track}, strict: true, args: func(s scratch) ([]string, error) {
		link, err := s.link("track"+extension(track), track)
		return append([]string{"-geotag", link}, tail...), err
	}}, t)
}
