package client

import (
	"bufio"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

const stamp = "20060102T150405Z"

var (
	monthFile  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}\.data$`)
	numeric    = regexp.MustCompile(`^[0-9]+$`)
	datePrefix = regexp.MustCompile(`^[0-9]{4}-`)
)

func validSpan(start, end string) bool {
	from, err := time.Parse(stamp, start)
	if err != nil || len(start) != len(stamp) {
		return false
	}
	if end == "" {
		return true
	}
	to, err := time.Parse(stamp, end)
	return err == nil && len(end) == len(stamp) && !to.Before(from)
}

func validImport(path string) bool {
	if platform.CheckRegularInput(path) != nil {
		return false
	}
	data, err := os.ReadFile(path)
	var rows []Interval
	if err != nil || json.Unmarshal(data, &rows) != nil || len(rows) == 0 {
		return false
	}
	for _, row := range rows {
		if !validSpan(row.Start, row.End) {
			return false
		}
	}
	return true
}

// timew can silently interpret a partial end timestamp as an open interval.
func validMonth(path string) bool {
	if platform.CheckRegularInput(path) != nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		body, _, _ := strings.Cut(lines.Text(), "#")
		parts := strings.Fields(body)
		if len(parts) == 0 {
			continue
		}
		if parts[0] != "inc" {
			return false
		}
		switch len(parts) {
		case 2:
			if !validSpan(parts[1], "") {
				return false
			}
		case 4:
			if parts[2] != "-" || !validSpan(parts[1], parts[3]) {
				return false
			}
		default:
			return false
		}
	}
	return lines.Err() == nil
}

func validDatabase(folder string) bool {
	dir := folder + "/data"
	files, err := os.ReadDir(dir)
	if err != nil {
		return os.IsNotExist(err)
	}
	for _, file := range files {
		if monthFile.MatchString(file.Name()) && !validMonth(dir+"/"+file.Name()) {
			return false
		}
	}
	return true
}

func ordered(a, b string) bool {
	if !date(a) || !date(b) {
		return false
	}
	return localClock(a) < localClock(b)
}

func localClock(s string) string {
	const midnight = "0000-00-00T00:00:00"
	return s + midnight[len(s):]
}
