package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Export says what to save, and where.
type Export struct {
	// Format is csv or json.
	Format  string
	Path    string
	Replace bool
	// Plugins is empty for the default ones.
	Plugins          []string
	Interval, Cycles int
	DryRun           bool
}

// Saved is a planned or finished export.
type Saved struct {
	Plugins      []string
	Empty        []string
	Overwrite    bool
	BytesWritten int64
	// Rows, Columns, and Uneven describe a CSV file. Uneven counts the rows that
	// came over a second too early or too late.
	Rows, Columns, Uneven int
	// Complete tells that each cycle after the first two gave its row. Under load, glances can start one row earlier.
	Complete bool
}

// Export checks the output, and saves the statistics unless it is a dry run.
func (c Client) Export(ctx context.Context, call provider.Call, e Export) (Saved, error) {
	if err := c.check(ctx, call); err != nil {
		return Saved{}, err
	}
	names, err := choose(e.Plugins, func(p Plugin) bool { return e.Format == "csv" && p.CSV || e.Format == "json" && p.JSON })
	if err != nil {
		return Saved{}, err
	}
	if len(names) == 0 {
		names = defaults()
	}
	// glances turns on processcount with either of them, and exports it too.
	if (slices.Contains(names, "processlist") || slices.Contains(names, "programlist")) && !slices.Contains(names, "processcount") {
		names = append(names, "processcount")
	}
	_, statErr := os.Lstat(e.Path)
	saved := Saved{Plugins: names, Empty: []string{}, Overwrite: statErr == nil}
	out := platform.FileOutput{Path: e.Path, Replace: e.Replace}
	if err := out.Check(); err != nil {
		return saved, checkError(err, e.Path)
	}
	if e.DryRun {
		return saved, nil
	}
	var data []byte
	saved.BytesWritten, err = out.Publish(func(stage string) error {
		if data, err = c.produce(ctx, call, e, names); err != nil {
			return err
		}
		if err := saved.describe(e, data); err != nil {
			return err
		}
		return os.WriteFile(stage, data, 0o600)
	}, func(r io.Reader) error {
		copied, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(copied, data) {
			return runtimeError()
		}
		return nil
	})
	return saved, outputError(err, e.Path)
}

// produce exports to a private folder, because glances can leave a second file.
func (c Client) produce(ctx context.Context, call provider.Call, e Export, names []string) ([]byte, error) {
	s, err := c.open(call)
	if err != nil {
		return nil, err
	}
	defer s.close()
	folder := filepath.Join(s.dir, "out")
	if os.Mkdir(folder, 0o700) != nil {
		return nil, runtimeError()
	}
	file := filepath.Join(folder, "glances."+e.Format)
	_, err = s.collect(ctx, names, e.Interval, e.Cycles, "--quiet", "--export", e.Format, "--export-"+e.Format+"-file", file)
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		return nil, runtimeError()
	}
	if len(files) > 1 {
		return nil, &Error{Code: CodeColumnsChanged, Reason: "columns_changed"}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, runtimeError()
	}
	return data, nil
}

func (s *Saved) describe(e Export, data []byte) error {
	var held []string
	var err error
	if e.Format == "csv" {
		held, err = s.describeCSV(data, e)
	} else {
		held, err = pluginsOfJSON(data)
	}
	if err != nil {
		return err
	}
	for _, name := range held {
		if !slices.Contains(s.Plugins, name) {
			return runtimeError()
		}
	}
	if len(held) == 0 {
		return &Error{Code: CodeNoData, Reason: "no_data"}
	}
	for _, name := range s.Plugins {
		if !slices.Contains(held, name) {
			s.Empty = append(s.Empty, name)
		}
	}
	return nil
}

func pluginsOfJSON(data []byte) ([]string, error) {
	var stats map[string]map[string]any
	if !utf8.Valid(data) || json.Unmarshal(data, &stats) != nil || stats == nil {
		return nil, runtimeError()
	}
	var held []string
	for name, values := range stats {
		if len(values) > 0 {
			held = append(held, name)
		}
	}
	return held, nil
}

// describeCSV reads the whole file and returns the plugins of its columns.
func (s *Saved) describeCSV(data []byte, e Export) ([]string, error) {
	if len(data) == 0 {
		return nil, nil
	}
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || !utf8.Valid(data) || data[len(data)-1] != '\n' || len(records) < 2 || records[0][0] != "timestamp" {
		return nil, runtimeError()
	}
	var held []string
	for _, column := range records[0][1:] {
		if name, _, _ := strings.Cut(column, "."); !slices.Contains(held, name) {
			held = append(held, name)
		}
	}
	var last time.Time
	for i, row := range records[1:] {
		at, err := time.ParseInLocation(time.DateTime, row[0], time.Local)
		if err != nil {
			return nil, runtimeError()
		}
		if gap := at.Sub(last) - time.Duration(e.Interval)*time.Second; i > 0 && gap.Abs() > time.Second {
			s.Uneven++
		}
		last = at
	}
	s.Rows, s.Columns = len(records)-1, len(records[0])
	s.Complete = s.Rows >= e.Cycles-(MinCycles-1)
	return held, nil
}
