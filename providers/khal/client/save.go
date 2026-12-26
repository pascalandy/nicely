package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,149}$`)

func newEvent(args []string) []byte {
	start, e := time.Parse(layout, args[2])
	end, f := time.Parse(layout, args[3])
	if e != nil || f != nil || !end.After(start) || !safeID.MatchString(args[1]) || strings.ContainsAny(args[4], "\r\n\x00") || strings.TrimSpace(args[4]) == "" {
		return nil
	}
	title := strings.NewReplacer("\\", "\\\\", ",", "\\,", ";", "\\;").Replace(args[4])
	const stamp = "20060102T150405Z"
	return []byte(strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Nicely//Khal//EN", "BEGIN:VEVENT", "UID:" + args[1], "DTSTAMP:" + time.Now().UTC().Format(stamp), "DTSTART:" + start.Format(stamp), "DTEND:" + end.Format(stamp), "SUMMARY:" + title, "END:VEVENT", "END:VCALENDAR", ""}, "\r\n"))
}

// Require one standalone event so the entire import has one publication point.
func identity(data []byte) string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) < 7 || lines[0] != "BEGIN:VCALENDAR" || lines[len(lines)-1] != "END:VCALENDAR" {
		return ""
	}
	var uid string
	var inside, done, start bool
	for _, line := range lines[1 : len(lines)-1] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return ""
		}
		name, _, _ := strings.Cut(strings.ToUpper(key), ";")
		switch name {
		case "BEGIN":
			if inside || done || value != "VEVENT" {
				return ""
			}
			inside = true
		case "END":
			if !inside || value != "VEVENT" {
				return ""
			}
			inside = false
			done = true
		case "UID":
			if !inside || uid != "" || !safeID.MatchString(value) {
				return ""
			}
			uid = value
		case "DTSTART":
			if !inside || start || value == "" {
				return ""
			}
			start = true
		}
	}
	if !done || !start {
		return ""
	}
	return uid
}

func save(ctx context.Context, call provider.Call, p wrap.Program, temp, op string) (Result, *contract.Outcome) {
	var r Result
	var data []byte
	args := call.Args
	if op == "new" {
		data = newEvent(args)
	} else {
		if platform.CheckRegularInput(args[1]) != nil {
			return r, fail(call, contract.UsageInvalid)
		}
		var err error
		data, err = os.ReadFile(args[1])
		if err != nil {
			return r, fail(call, contract.UsageInvalid)
		}
	}
	uid := identity(data)
	if uid == "" || !uniquePath(args[0], uid) {
		return r, fail(call, contract.UsageInvalid)
	}
	r.Output = args[0] + "/" + uid + ".ics"
	if op == "import" && platform.CheckDistinctPaths(args[1], r.Output) != nil {
		return r, fail(call, contract.UsageInvalid)
	}
	out := platform.FileOutput{Path: r.Output}
	dry := call.Flags["dry-run"] == "true"
	if err := out.Check(); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return r, fail(call, contract.UsageInvalid)
		}
		r.Overwrite = true
		if call.Flags["force"] != "true" {
			if dry {
				o := provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(r.Output)})
				return r, &o
			}
			if ok, o := provider.ConfirmOverwrite(ctx, call, r.Output); !ok {
				return r, &o
			}
		}
		out.Replace = true
		if out.Check() != nil {
			return r, fail(call, contract.UsageInvalid)
		}
	}
	if dry {
		return r, nil
	}
	input := temp + "/input.ics"
	if os.WriteFile(input, data, 0o600) != nil {
		return r, fail(call, contract.Runtime)
	}
	p.Args = append(p.Args, "import", "--batch", "-a", "local", input)
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return r, problem
	}
	if end.Exit != 0 {
		o := end.Failed()
		return r, &o
	}
	generated, err := os.ReadFile(temp + "/events/" + uid + ".ics")
	if err != nil || identity(generated) != uid {
		o := end.Malformed()
		return r, &o
	}
	// Publish the validated original to preserve properties Khal normalizes.
	_, err = out.Publish(func(path string) error { return os.WriteFile(path, data, 0o600) }, func(src io.Reader) error {
		got, err := io.ReadAll(src)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, data) {
			return fs.ErrInvalid
		}
		return nil
	})
	if err != nil {
		return r, fail(call, contract.Runtime)
	}
	r.Count = 1
	return r, nil
}

// A vdir may store an event under a filename unrelated to its UID. Never
// create a second copy or silently redirect --force to another filename.
func uniquePath(folder, uid string) bool {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Name() == uid+".ics" || !strings.HasSuffix(entry.Name(), ".ics") {
			continue
		}
		path := folder + "/" + entry.Name()
		if entry.Type()&os.ModeSymlink != 0 || platform.CheckRegularInput(path) != nil {
			return false
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		text := strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "").Replace(string(data))
		for line := range strings.SplitSeq(text, "\n") {
			key, value, _ := strings.Cut(line, ":")
			if strings.EqualFold(key, "UID") && strings.TrimSuffix(value, "\r") == uid {
				return false
			}
		}
	}
	return true
}
