package client

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// step is one checked filter call. Its values follow the options in the order of the user.
type step struct {
	name   string
	names  []string
	values map[string]string
}

// has reports whether an option is on. A boolean with the value 0 is off.
func (s step) has(name string) bool {
	value, given := s.values[name]
	return given && value != "0" && value != "n"
}

func (s step) count(names ...string) int {
	n := 0
	for _, name := range names {
		if s.has(name) {
			n++
		}
	}
	return n
}

// The options of track that take an interval, or work without one.
var bare = []string{"merge", "split", "sdistance"}

var (
	distance = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?\s*(m|ft|feet|k|km|nm|mi|fa)?$`)
	height   = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?\s*(m|f|ft|feet|k|km|nm|mi|fa)?$`)
	source   = regexp.MustCompile(`(?i)^[wrt]`)
)

// parseSteps checks every step before gpsbabel starts, because gpsbabel ignores an unknown or missing option.
func parseSteps(w *work, texts []string, filters []Filter) ([]string, []string, error) {
	var args, files []string
	depth := 0
	for i, text := range texts {
		s := step{values: map[string]string{}}
		words := strings.Split(text, ",")
		s.name = words[0]
		of := slices.IndexFunc(filters, func(f Filter) bool { return f.Name == s.name })
		if of < 0 {
			return nil, nil, usage("step", fmt.Sprintf("no filter has the name %.60q", s.name))
		}
		for at, word := range words[1:] {
			name, value, given := strings.Cut(word, "=")
			if _, twice := s.values[name]; twice {
				return nil, nil, usage("step", fmt.Sprintf("%s names the option %.60q twice", s.name, name))
			}
			o, err := checkOption("step", "the filter "+s.name, name, value, filters[of].Options)
			if err != nil {
				return nil, nil, err
			}
			if o.Type != "boolean" && value == "" && !slices.Contains(bare, name) {
				return nil, nil, usage("step", fmt.Sprintf("%s needs a value for %s", s.name, name))
			}
			s.names, s.values[name] = append(s.names, name), value
			if o.Type == "file" {
				files = append(files, value)
				copied := w.path(fmt.Sprintf("vertices-%d.txt", i))
				if err := copyVertices(value, copied, s.name == "polygon"); err != nil {
					return nil, nil, err
				}
				word = name + "=" + copied
			} else if given && value == "" {
				word = name
			}
			words[at+1] = word
		}
		if problem := s.problem(&depth); problem != "" {
			return nil, nil, usage("step", s.name+" "+problem)
		}
		args = append(args, "-x", strings.Join(words, ","))
	}
	if depth > 0 {
		return nil, nil, usage("step", "stack keeps a list that no later step pops")
	}
	return args, files, nil
}

// problem says what a step lacks. gpsbabel exits 0 for many of these, and gives a wrong or an empty result.
func (s step) problem(depth *int) string {
	for _, name := range []string{"distance", "sdistance", "add"} {
		value, given := s.values[name]
		pattern := distance
		if name == "add" {
			pattern = height
		}
		if given && value != "" && s.name != "bend" && !pattern.MatchString(strings.ToLower(value)) {
			return fmt.Sprintf("cannot read the length %.40q. Give a number and a unit, such as 1.5km or 200ft", value)
		}
	}
	exactly := func(names ...string) string {
		if s.count(names...) != 1 {
			return "needs exactly one of " + strings.Join(names, ", ")
		}
		return ""
	}
	some := func(names ...string) string {
		if s.count(names...) == 0 {
			return "needs at least one of " + strings.Join(names, ", ")
		}
		return ""
	}
	every := func(names ...string) string {
		if s.count(names...) != len(names) {
			return "needs " + strings.Join(names, ", ")
		}
		return ""
	}
	first := func(problems ...string) string {
		for _, problem := range problems {
			if problem != "" {
				return problem
			}
		}
		return ""
	}
	switch s.name {
	case "arc":
		return first(every("distance"), exactly("file", "rte", "trk"))
	case "polygon":
		return every("file")
	case "radius":
		return first(every("lat", "lon", "distance"), s.within("lat", 90), s.within("lon", 180))
	case "position":
		return every("distance")
	case "duplicate":
		return some("shortname", "location")
	case "height":
		return some("add", "wgs84tomsl")
	case "interpolate":
		if s.has("route") && s.has("time") {
			return "cannot use time for a route"
		}
		return exactly("time", "distance")
	case "simplify":
		if s.count("crosstrack", "length", "relative") > 1 {
			return "takes only one of crosstrack, length, relative"
		}
		return exactly("count", "error")
	case "resample":
		return some("decimate", "interpolate", "average")
	case "nuketypes":
		return some(kinds...)
	case "sort":
		for _, group := range [][]string{{"description", "gcid", "shortname", "time"}, {"rtedesc", "rtename", "rtenum"}, {"trkdesc", "trkname", "trknum"}} {
			if s.count(group...) > 1 {
				return "takes only one of " + strings.Join(group, ", ")
			}
		}
		return some("description", "gcid", "shortname", "time", "rtedesc", "rtename", "rtenum", "trkdesc", "trkname", "trknum")
	case "discard":
		if s.has("hdopandvdop") {
			return every("hdopandvdop", "hdop", "vdop")
		}
		if len(s.names) == 0 {
			return "needs a rule, such as hdop or elemin"
		}
	case "transform":
		for _, name := range []string{"wpt", "rte", "trk"} {
			if value, given := s.values[name]; given && (!source.MatchString(value) || strings.EqualFold(value[:1], name[:1])) {
				return fmt.Sprintf("takes another kind of data for %s: wpt, rte, or trk", name)
			}
		}
		return exactly("wpt", "rte", "trk")
	case "track":
		if len(s.names) == 0 {
			return "needs an action, such as pack or split"
		}
	case "stack":
		return first(exactly("push", "pop", "swap"), s.stack(depth))
	}
	return ""
}

// stack follows the number of saved lists.
func (s step) stack(depth *int) string {
	owner := map[string]string{"copy": "push", "append": "pop", "discard": "pop", "replace": "pop", "depth": "swap"}
	for _, name := range s.names {
		if of, ok := owner[name]; ok && !s.has(of) {
			return name + " needs " + of
		}
	}
	if s.count("append", "discard", "replace") > 1 {
		return "takes only one of append, discard, replace"
	}
	need := 1
	if value, given := s.values["depth"]; given {
		need, _ = strconv.Atoi(value)
	}
	switch {
	case s.has("push"):
		*depth++
	case need < 1 || need > *depth:
		return fmt.Sprintf("needs %d saved lists, and %d exist", max(need, 1), *depth)
	case s.has("pop"):
		*depth--
	}
	return ""
}

func (s step) within(name string, limit float64) string {
	if n, _ := strconv.ParseFloat(s.values[name], 64); n < -limit || n > limit {
		return fmt.Sprintf("takes a %s from -%g to %g", name, limit, limit)
	}
	return ""
}

// copyVertices checks a file of vertices, and copies it to a path without a comma.
// gpsbabel skips a wrong line, and takes a polygon that is not closed for another shape.
func copyVertices(from, to string, closed bool) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return failed(err)
	}
	bad := func(format string, args ...any) error {
		return &Refusal{Code: CodeInvalidVertices, Path: from, Err: fmt.Errorf(format, args...)}
	}
	var start, last [2]float64
	open, total, line := 0, 0, 0
	for text := range strings.Lines(string(data)) {
		line++
		text, _, _ = strings.Cut(text, "#")
		words := strings.Fields(text)
		if len(words) == 0 {
			continue
		}
		if len(words) != 2 {
			return bad("line %d needs a latitude and a longitude", line)
		}
		lat, latErr := strconv.ParseFloat(words[0], 64)
		lon, lonErr := strconv.ParseFloat(words[1], 64)
		if latErr != nil || lonErr != nil || !(lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180) {
			return bad("line %d holds no valid coordinates", line)
		}
		total++
		if last = [2]float64{lat, lon}; open == 0 {
			start = last
		}
		if open++; closed && open > 1 && last == start {
			if open < 4 {
				return bad("the polygon that ends on line %d has fewer than three corners", line)
			}
			open = 0
		}
	}
	switch {
	case total == 0:
		return bad("the file holds no vertex")
	case closed && open > 0:
		return bad("the last polygon is not closed. Repeat its first vertex at the end")
	}
	if err := os.WriteFile(to, data, 0o600); err != nil {
		return failed(err)
	}
	return nil
}
