package client

import (
	"regexp"
	"slices"
	"strings"
)

// steps lists the pipeline steps that only transform, by the group of commands that they belong to.
// read and write belong to the client. external runs a command, tee and materialize write files, and the rest gives no dataset.
var steps = map[string][]string{
	"raster": {"aspect", "blend", "clip", "color-map", "edit", "fill-nodata", "hillshade", "neighbors", "nodata-to-alpha", "overview", "pansharpen", "proximity", "reclassify", "reproject", "resize", "rgb-to-palette", "roughness", "scale", "select", "set-type", "sieve", "slope", "tpi", "tri", "unscale", "viewshed"},
	"vector": {"buffer", "check-coverage", "check-geometry", "clean-coverage", "clip", "combine", "concave-hull", "convex-hull", "dissolve", "edit", "explode-collections", "filter", "limit", "make-point", "make-valid", "rename-layer", "reproject", "segmentize", "select", "set-field-type", "set-geom-type", "simplify", "simplify-coverage", "sort", "sql", "swap-xy"},
}

// crossing lists the steps of "pipeline" that turn a raster into shapes, or shapes into a raster.
var crossing = map[string][]string{
	"raster": {"as-features", "contour", "footprint", "polygonize"},
	"vector": {"grid", "rasterize"},
}

// plainValue names the flag that a step takes as a bare value, as in "buffer 0.1".
var plainValue = map[string]string{
	"raster blend": "overlay", "raster pansharpen": "spectral", "raster select": "band", "vector grid": "method",
	"vector buffer": "distance", "vector segmentize": "max-length", "vector select": "fields", "vector simplify": "tolerance", "vector simplify-coverage": "tolerance", "vector sql": "sql",
}

var (
	word    = regexp.MustCompile(`'([^']*)'|"([^"]*)"|([^\s'"]+)`)
	integer = regexp.MustCompile(`^[0-9]+$`)
)

// split cuts a step into words. Quotes keep spaces, as in where='kind = 1'.
func split(step string) []string {
	var list []string
	end := -1
	for _, m := range word.FindAllStringSubmatchIndex(step, -1) {
		text := strings.Trim(step[m[0]:m[1]], `'"`)
		if m[0] == end {
			list[len(list)-1] += text
		} else {
			list = append(list, text)
		}
		end = m[1]
	}
	return list
}

// readSteps turns each step into the words for gdal. A step takes the flags of the command with its name, and each value passes the same checks.
func readSteps(r Request, t *task) error {
	groups := []string{"raster", "vector"}
	if r.Verb != "pipeline" {
		groups = []string{strings.TrimSuffix(r.Verb, " pipeline")}
	}
	for _, step := range r.Lists["step"] {
		var args []string
		var files []flagFile
		err := invalid("step", "%q is no step that this command runs", step)
		words := split(step)
		for _, group := range groups {
			known := steps[group]
			if r.Verb == "pipeline" {
				known = slices.Concat(known, crossing[group])
			}
			if len(words) == 0 || !slices.Contains(known, words[0]) {
				continue
			}
			// select and a few others exist in both groups, so the first group that takes the flags wins.
			if args, files, err = r.step(group, words); err == nil {
				break
			}
		}
		if err != nil {
			return err
		}
		t.steps = append(append(t.steps, "!"), args...)
		t.extra = append(t.extra, files...)
	}
	return nil
}

func (r Request) step(group string, words []string) ([]string, []flagFile, error) {
	name, rest := words[:1], words[1:]
	if name[0] == "limit" {
		if len(rest) != 1 || !integer.MatchString(rest[0]) {
			return nil, nil, invalid("step", "limit needs one whole number")
		}
		return words, nil, nil
	}
	if name[0] == "overview" && len(rest) > 0 {
		name, rest = words[:2], words[2:]
	}
	sub := Request{Verb: group + " " + strings.Join(name, " "), Flags: map[string]string{}, Lists: map[string][]string{}, declared: r.declared}
	declared := r.declared(sub.Verb)
	if declared == nil {
		return nil, nil, invalid("step", "%q is no step that this command runs", strings.Join(name, " "))
	}
	for len(rest) > 0 {
		whole := rest[0]
		flag, value, given := strings.Cut(rest[0], "=")
		flag, long := strings.CutPrefix(flag, "--")
		if !long {
			flag, value, given = plainValue[sub.Verb], rest[0], true
		}
		rest = rest[1:]
		f, ok := declared[flag]
		_, twice := sub.Flags[flag]
		if !ok || twice || flag == "force" {
			return nil, nil, invalid("step", "%s does not accept %q", sub.Verb, whole)
		}
		switch {
		case f.Value == "" && !given:
			value = "true"
		case f.Value == "":
			return nil, nil, invalid("step", "--%s takes no value", flag)
		case !given && len(rest) == 0:
			return nil, nil, invalid("step", "--%s needs a value", flag)
		case !given:
			value, rest = rest[0], rest[1:]
		}
		if len(f.Values) > 0 && !slices.Contains(f.Values, value) {
			return nil, nil, invalid("step", "--%s accepts %s", flag, strings.Join(f.Values, ", "))
		}
		if (f.Type == "integer" || f.Type == "number") && !numberForm.MatchString(value) {
			return nil, nil, invalid("step", "--%s needs a number, not %q", flag, value)
		}
		if f.Variadic {
			sub.Lists[flag] = append(sub.Lists[flag], value)
		} else {
			sub.Flags[flag] = value
		}
	}
	args, files, err := sub.options("method")
	if err != nil {
		return nil, nil, err
	}
	if sub.Verb == "vector grid" {
		name = append(slices.Clone(name), sub.Flags["method"])
	}
	return slices.Concat(name, args), files, nil
}

func pipeline(s *session, t *task) error {
	args := append(strings.Fields(t.Verb), "read", "--input="+local(t.inputs[0]))
	args = append(append(args, t.steps...), "!", "write", "--output="+t.result, "--output-format="+t.driver)
	if _, err := s.gdal(append(args, shapeColumn(t.driver)...)...); err != nil {
		return err
	}
	return s.inspect(t)
}
