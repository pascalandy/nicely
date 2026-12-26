package client

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// The flags whose value is not plain text, by name. A name means the same thing in every command.
var (
	crsFlags  = []string{"crs", "input-crs", "output-crs", "bbox-crs", "geometry-crs", "position-crs"}
	fileFlags = []string{"overlay", "spectral", "zones", "mask", "like", "layer-file", "color-map"}
	// listFlags holds how many numbers a list takes. Zero means any count.
	listFlags = map[string][]int{
		"bbox": {4}, "extent": {4}, "window": {4}, "size": {1, 2}, "resolution": {2}, "position": {2, 3}, "levels": {0}, "target-values": {0},
		"weights": {0}, "burn": {0}, "init": {0}, "input-nodata": {0}, "output-nodata": {0},
	}
	// renamed gives the flag of gdal behind a flag of the provider that has another name.
	renamed = map[string]string{"layer-file": "method", "with-height": "3d"}
)

var (
	crsForm    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*:[A-Za-z0-9._-]+$`)
	numberForm = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?%?$`)
	queryForm  = regexp.MustCompile(`(?is)^\s*(select|with)\s`)
)

// checkText refuses the forms that make gdal open something else: a virtual path, an address, or a file that holds the value.
func checkText(name, value string) error {
	lower := strings.ToLower(value)
	if value == "" || strings.HasPrefix(value, "@") || strings.Contains(lower, "/vsi") || strings.Contains(lower, "://") || strings.ContainsAny(value, "\x00\n\r") {
		return invalid("text", "--%s does not accept %q", name, value)
	}
	return nil
}

func checkNumbers(name, value string, counts []int) error {
	parts := strings.Split(value, ",")
	for _, p := range parts {
		named := (name == "resolution" && slices.Contains([]string{"same", "average", "common", "highest", "lowest"}, value)) || strings.HasSuffix(name, "nodata") && slices.Contains([]string{"nan", "none"}, p)
		if !named && !numberForm.MatchString(p) {
			return invalid("numbers", "--%s needs numbers separated by commas, not %q", name, value)
		}
	}
	if counts[0] != 0 && numberForm.MatchString(parts[0]) && !slices.Contains(counts, len(parts)) {
		return invalid("numbers", "--%s has %d numbers", name, len(parts))
	}
	return nil
}

func checkValue(name, value string) error {
	switch {
	case slices.Contains(crsFlags, name):
		if (name != "position-crs" || (value != "pixel" && value != "dataset")) && !crsForm.MatchString(value) {
			return invalid("crs", "--%s needs an authority and a code, not %q", name, value)
		}
	case name == "sql":
		if err := checkText(name, value); err != nil {
			return err
		}
		if !queryForm.MatchString(value) || strings.Contains(value, ";") || strings.Contains(strings.ToLower(value), "geocode") {
			return invalid("sql", "--sql needs one SELECT statement")
		}
	case listFlags[name] != nil:
		return checkNumbers(name, value, listFlags[name])
	default:
		return checkText(name, value)
	}
	return nil
}

// flagFile is a file that a flag names. text is a plain text file, which gdal does not open as a dataset.
type flagFile struct {
	path string
	text bool
}

// settled refuses a private copy of a database whose last changes are still in a file beside it.
func settled(path string) error {
	for _, end := range []string{"-wal", "-journal"} {
		if info, err := os.Stat(path + end); err == nil && info.Size() > 0 {
			return invalid("busy", "%q holds changes that are not in %q yet", path+end, path)
		}
	}
	return nil
}

// checkInput accepts a local file. A folder is a dataset only for some commands.
func checkInput(path string, folder bool) error {
	if strings.HasPrefix(path, "/vsi") {
		return invalid("input", "%q is a virtual path of gdal", path)
	}
	if info, err := os.Stat(path); folder && err == nil && info.IsDir() {
		return nil
	}
	if err := platform.CheckRegularInput(path); err != nil {
		return invalid("input", "%s", err)
	}
	return nil
}

// local gives a path that gdal reads as a file, never as an option, a driver prefix, or an address.
func local(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return "./" + path
}

// options turns the flags of the call into arguments of gdal, and gives the files that they name.
func (r Request) options(skip ...string) (args []string, read []flagFile, err error) {
	var names []string
	for name := range r.Flags {
		names = append(names, name)
	}
	for name := range r.Lists {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if name == "force" || name == "dry-run" || slices.Contains(skip, name) {
			continue
		}
		values, list := r.Lists[name]
		if !list {
			values = []string{r.Flags[name]}
		}
		flag := name
		if own := renamed[name]; own != "" {
			flag = own
		}
		for _, value := range values {
			switch {
			case (value == "true" || value == "false") && r.declared(r.Verb)[name].Value == "":
				if value == "true" {
					args = append(args, "--"+flag)
				}
				continue
			case slices.Contains(fileFlags, name):
				if err := checkInput(value, false); err != nil {
					return nil, nil, err
				}
				read = append(read, flagFile{value, name == "color-map"})
				value = local(value)
			default:
				if err := checkValue(name, value); err != nil {
					return nil, nil, err
				}
			}
			args = append(args, "--"+flag+"="+value)
		}
	}
	return args, read, nil
}
