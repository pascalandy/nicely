package client

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/wrap"
)

// Option is one option of a format or a filter, as gpsbabel lists it.
type Option struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Default     string `json:"default"`
	Minimum     string `json:"minimum"`
	Maximum     string `json:"maximum"`
	Description string `json:"description"`
}

// Format is one file format. Reads and Writes hold waypoints, tracks, and routes.
type Format struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Extensions  []string `json:"extensions"`
	Reads       []string `json:"reads"`
	Writes      []string `json:"writes"`
	Options     []Option `json:"options"`
}

// Filter is one filter.
type Filter struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Options     []Option `json:"options"`
}

// hidden lists the options that write another file, replace the input, wait, or talk to a receiver.
var hidden = []string{"csv", "dump-file", "overwrite", "sleep", "pause", "get_posn", "erase", "erase_only", "append_positioning", "baud", "style"}

var kinds = []string{"waypoints", "tracks", "routes"}

// Formats lists the formats that work on files. A serial format needs a receiver.
func (c Client) Formats(ctx context.Context) ([]Format, error) {
	rows, err := c.list(ctx, "-^3")
	if err != nil {
		return nil, err
	}
	formats, skip := []Format{}, false
	for _, row := range rows {
		if row[0] == "option" {
			if o, err := readOption(row); err != nil {
				return nil, err
			} else if !skip && !slices.Contains(hidden, o.Name) {
				last := &formats[len(formats)-1]
				last.Options = append(last.Options, o)
			}
			continue
		}
		if len(row) < 5 || len(row[1]) != 6 || !slices.Contains([]string{"file", "internal", "serial"}, row[0]) {
			return nil, drift(row)
		}
		// The format random makes test data, and xcsv needs the style of its own flag.
		if skip = row[0] == "serial" || row[2] == "random" || row[2] == "xcsv"; skip {
			continue
		}
		f := Format{Name: row[2], Description: row[4], Extensions: []string{}, Reads: []string{}, Writes: []string{}, Options: []Option{}}
		if row[3] != "" {
			f.Extensions = strings.Split(row[3], "/")
		}
		for i, kind := range kinds {
			if row[1][2*i] == 'r' {
				f.Reads = append(f.Reads, kind)
			}
			if row[1][2*i+1] == 'w' {
				f.Writes = append(f.Writes, kind)
			}
		}
		formats = append(formats, f)
	}
	return formats, nil
}

// Filters lists the filters.
func (c Client) Filters(ctx context.Context) ([]Filter, error) {
	rows, err := c.list(ctx, "-%1")
	if err != nil {
		return nil, err
	}
	filters := []Filter{}
	for _, row := range rows {
		if row[0] == "option" {
			o, err := readOption(row)
			if err != nil {
				return nil, err
			}
			filters[len(filters)-1].Options = append(filters[len(filters)-1].Options, o)
			continue
		}
		if len(row) != 3 {
			return nil, drift(row)
		}
		filters = append(filters, Filter{Name: row[0], Description: row[1], Options: []Option{}})
	}
	return filters, nil
}

// list reads one machine list. Its first row names a format or a filter, never an option.
func (c Client) list(ctx context.Context, flag string) ([][]string, error) {
	ended, problem := wrap.Exec(ctx, c.Call, c.program([]string{flag}))
	if problem != nil {
		return nil, &OutcomeError{*problem}
	}
	var rows [][]string
	for line := range strings.Lines(string(ended.Stdout)) {
		// The line after a format holds only the address of its manual page.
		if line = strings.TrimSuffix(line, "\n"); strings.TrimSpace(line) != "" && line[0] != '\t' {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	if ended.Exit != 0 || len(rows) == 0 || rows[0][0] == "option" {
		return nil, failed(errors.New("gpsbabel gave no list of its formats and filters"))
	}
	return rows, nil
}

func readOption(row []string) (Option, error) {
	if len(row) < 8 {
		return Option{}, drift(row)
	}
	return Option{Name: row[2], Description: row[3], Type: row[4], Default: row[5], Minimum: row[6], Maximum: row[7]}, nil
}

func drift(row []string) error {
	return failed(fmt.Errorf("gpsbabel gave an unknown list: %.80q", strings.Join(row, " ")))
}

// boolean lists the values that gpsbabel takes for a boolean. An option without a value is true.
var boolean = map[string]bool{"": true, "0": false, "1": true, "y": true, "n": false}

// checkOption refuses an option that gpsbabel would ignore, or read in another way.
func checkOption(field, owner, name, value string, known []Option) (Option, error) {
	i := slices.IndexFunc(known, func(o Option) bool { return o.Name == name })
	if i < 0 {
		return Option{}, usage(field, fmt.Sprintf("%s has no option %.60q here", owner, name))
	}
	o := known[i]
	if !clean(value) {
		return o, usage(field, fmt.Sprintf("the value of %s cannot hold a comma or a line end", name))
	}
	switch o.Type {
	case "boolean":
		if _, ok := boolean[value]; !ok {
			return o, usage(field, fmt.Sprintf("%s takes 0 or 1", name))
		}
	case "integer", "float":
		n, err := strconv.ParseFloat(value, 64)
		if o.Type == "integer" {
			var whole int64
			whole, err = strconv.ParseInt(value, 10, 32)
			n = float64(whole)
		}
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return o, usage(field, fmt.Sprintf("%s takes a number (%s)", name, o.Type))
		}
		if low, err := strconv.ParseFloat(o.Minimum, 64); err == nil && n < low {
			return o, usage(field, fmt.Sprintf("%s must be at least %s", name, o.Minimum))
		}
		if high, err := strconv.ParseFloat(o.Maximum, 64); err == nil && n > high {
			return o, usage(field, fmt.Sprintf("%s must be at most %s", name, o.Maximum))
		}
	case "string":
	case "file":
		if err := checkInput(field, value); err != nil {
			return o, err
		}
	default:
		return o, usage(field, fmt.Sprintf("the option %s is not available here", name))
	}
	return o, nil
}

// extension maps a file extension to the one format that a user most likely means.
var extension = map[string]string{
	"gpx": "gpx", "kml": "kml", "geojson": "geojson", "tcx": "gtrnctr", "crs": "gtrnctr", "hst": "gtrnctr", "fit": "garmin_fit",
	"loc": "geo", "nmea": "nmea", "igc": "igc", "gdb": "gdb", "gpi": "garmin_gpi", "osm": "osm", "shp": "shape", "csv": "unicsv",
	"gtm": "gtm", "usr": "lowranceusr", "tpg": "tpg", "cup": "cup", "srt": "subrip", "html": "html", "vcf": "vcard", "jpg": "exif",
	"jpeg": "exif", "ht": "humminbird_ht", "hwr": "humminbird",
}

// choose finds a format by its name, or by the extension of the path.
func choose(field, name, path string, formats []Format, reading bool) (Format, error) {
	if name == "" {
		name = extension[strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))]
		if name == "" {
			return Format{}, usage(field, fmt.Sprintf("name the format of %.200q", path))
		}
	}
	i := slices.IndexFunc(formats, func(f Format) bool { return f.Name == name })
	if i < 0 {
		return Format{}, usage(field, fmt.Sprintf("no file format has the name %.60q", name))
	}
	f := formats[i]
	if reading && len(f.Reads) == 0 {
		return f, usage(field, "gpsbabel cannot read the format "+name)
	}
	if !reading && (len(f.Writes) == 0 || name == "exif") {
		return f, usage(field, "gpsbabel cannot write a new file in the format "+name)
	}
	return f, nil
}
