// Package client confines Khal's index and imports to private storage.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type (
	Client struct{ Manifest []byte }
	Event  struct {
		UID   string `json:"uid"`
		Title string `json:"title"`
		Start string `json:"start"`
		End   string `json:"end"`
	}
)

type Result struct {
	Events    []Event
	Text      string
	Count     int
	Outputs   []string
	Skipped   []string
	Overwrite bool
}

const (
	layout   = "2006-01-02 15:04"
	settings = `
[sqlite]
path = :memory:
[locale]
default_timezone = UTC
local_timezone = UTC
dateformat = %Y-%m-%d
longdateformat = %Y-%m-%d
timeformat = %H:%M
datetimeformat = %Y-%m-%d %H:%M
longdatetimeformat = %Y-%m-%d %H:%M
`
)

func refusal(call provider.Call, code contract.Code, key, path string) *contract.Outcome {
	o := provider.Fail(call, code, "khal.error."+key, "khal.hint."+key, map[string]any{"Path": provider.Display(path)})
	return &o
}

func invalid(call provider.Call, key string) *contract.Outcome {
	return refusal(call, contract.UsageInvalid, key, "")
}

func fail(call provider.Call, code contract.Code) *contract.Outcome {
	return refusal(call, code, "runtime", "")
}

func (c Client) Run(ctx context.Context, call provider.Call) (Result, *contract.Outcome) {
	p := wrap.Program{Name: "khal", Manifest: c.Manifest, Env: map[string]string{"LC_ALL": "C", "COLUMNS": "1000000", "TZ": "UTC"}}
	var r Result
	op := strings.TrimPrefix(call.Path, "khal ")
	var files map[string]previous
	if op == "new" || op == "import" {
		var err error
		files, err = inspect(call.Args[0])
		if err != nil {
			return r, invalid(call, "folder")
		}
	}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return r, problem
	}
	temp, err := os.MkdirTemp("", "khal-")
	if err != nil {
		return r, fail(call, contract.Runtime)
	}
	defer func() { _ = os.RemoveAll(temp) }()

	args := call.Args
	dir := temp + "/events"
	if err = os.Mkdir(dir, 0o700); err != nil {
		return r, fail(call, contract.Runtime)
	}
	if op != "printcalendars" && op != "new" && op != "import" && op != "printics" {
		if !snapshot(args[0], dir) {
			return r, invalid(call, "folder")
		}
	}
	cfg := temp + "/config"
	config := "[[local]]\npath = \"" + dir + "\"\n"
	if op == "printcalendars" {
		config, err = calendars(args[0], dir)
		if err != nil {
			return r, invalid(call, "folder")
		}
	}
	if strings.ContainsAny(dir, "\r\n\"") || os.WriteFile(cfg, []byte("[calendars]\n"+config+settings), 0o600) != nil {
		return r, fail(call, contract.Runtime)
	}
	p.Args = []string{"--no-color", "-c", cfg}
	if op == "new" || op == "import" {
		return save(ctx, call, p, temp, files)
	}
	previewCount := 0
	cmd := []string{op}
	switch op {
	case "list", "calendar":
		start, e := time.Parse(time.DateOnly, args[1])
		end, f := time.Parse(time.DateOnly, args[2])
		if e != nil || f != nil {
			return r, invalid(call, "date")
		}
		if end.Before(start) {
			return r, invalid(call, "range")
		}
	case "at":
		if _, err = time.Parse(layout, args[1]); err != nil {
			return r, invalid(call, "date")
		}
		args = append([]string{args[0]}, strings.Fields(args[1])...)
	case "printics":
		data, err := readCalendar(args[0])
		if err != nil {
			return r, invalid(call, "file")
		}
		counts := components(data)
		if counts == nil {
			return r, invalid(call, "damaged")
		}
		previewCount = len(counts)
		input := temp + "/preview.ics"
		if os.WriteFile(input, data, 0o600) != nil {
			return r, fail(call, contract.Runtime)
		}
		cmd = append(cmd, platform.FileArg(input))
	}
	if op == "list" || op == "at" || op == "search" {
		cmd = append(cmd, "--json", "all")
	}
	if op != "printics" {
		cmd = append(cmd, "--")
		cmd = append(cmd, args[1:]...)
	}
	p.Args = append(p.Args, cmd...)
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return r, problem
	}
	if end.Exit != 0 {
		if op == "printics" && (bytes.Contains(end.Stderr, []byte("ValueError")) || bytes.Contains(end.Stderr, []byte("Invalid")) || bytes.Contains(end.Stderr, []byte("KeyError"))) {
			return r, invalid(call, "damaged")
		}
		o := end.Failed()
		return r, &o
	}
	if op != "printics" && op != "printcalendars" {
		r.Skipped = []string{}
		// sources/calendar-runs.txt: an index failure can still exit zero.
		for line := range strings.SplitSeq(string(end.Stderr), "\n") {
			if file, ok := strings.CutPrefix(line, "warning: Skipping local/"); ok {
				name, _, ok := strings.Cut(file, ".ics:")
				if !ok {
					return r, fail(call, contract.Runtime)
				}
				r.Skipped = append(r.Skipped, name+".ics")
			}
		}
	}
	if !r.decode(op, end.Stdout) || op == "printics" && r.Count != previewCount {
		o := end.Malformed()
		return r, &o
	}
	if op == "printcalendars" {
		names := strings.Split(r.Text, "\n")
		if len(names) != strings.Count(config, "[[") {
			return r, fail(call, contract.Runtime)
		}
		for _, name := range names {
			if !strings.Contains(config, "[["+name+"]]") {
				return r, fail(call, contract.Runtime)
			}
			config = strings.Replace(config, "[["+name+"]]", "", 1)
		}
	}
	if op == "printics" {
		r.Text = strings.Replace(r.Text, temp+"/preview.ics", args[0], 1)
	}
	return r, nil
}

// Snapshot only regular event files. Khal never opens the user's calendar for writing.
func snapshot(src, dst string) bool {
	entries, err := os.ReadDir(src)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".ics") {
			continue
		}
		path := src + "/" + entry.Name()
		data, err := readCalendar(path)
		if err != nil || os.WriteFile(filepath.Join(dst, entry.Name()), data, 0o600) != nil {
			return false
		}
	}
	return true
}

var heading = regexp.MustCompile(`^([0-9]+) events? found in [^\n]+(\n|$)`)

func (r *Result) decode(op string, data []byte) bool {
	r.Text = strings.TrimSpace(string(data))
	switch op {
	case "calendar":
		r.Count = strings.Count(r.Text, "\n") + 1
		return strings.HasPrefix(r.Text, "Mo Tu We Th Fr Sa Su") && r.Count >= 5
	case "printcalendars":
		for name := range strings.SplitSeq(r.Text, "\n") {
			if !safeID.MatchString(name) {
				return false
			}
			r.Count++
		}
		return r.Count > 0
	case "printics":
		parts := heading.FindStringSubmatch(r.Text)
		if parts == nil {
			return false
		}
		r.Count, _ = strconv.Atoi(parts[1])
		return r.Count == 0 && len(r.Text) == len(parts[0]) || r.Count > 0 && len(r.Text) > len(parts[0])
	}
	r.Events = []Event{}
	d := json.NewDecoder(bytes.NewReader(data))
	for i := 0; ; i++ {
		var batch []Event
		err := d.Decode(&batch)
		if errors.Is(err, io.EOF) {
			return i > 0 || op == "search"
		}
		if err != nil || batch == nil {
			return false
		}
		for _, ev := range batch {
			if ev.UID == "" || ev.Start == "" || ev.End == "" {
				return false
			}
		}
		r.Events = append(r.Events, batch...)
		r.Count = len(r.Events)
	}
}

// Register one private, empty calendar for each named directory. Listing
// calendars needs only their names, never the contents of their events.
func calendars(root, dir string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var config strings.Builder
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !safeID.MatchString(entry.Name()) {
			return "", os.ErrInvalid
		}
		path := dir + "/" + entry.Name()
		if err := os.Mkdir(path, 0o700); err != nil {
			return "", err
		}
		config.WriteString("[[" + entry.Name() + "]]\npath = \"" + path + "\"\n")
	}
	if config.Len() == 0 {
		return "", os.ErrInvalid
	}
	return config.String(), nil
}
